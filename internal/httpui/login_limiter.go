// Licensed to the Apache Software Foundation (ASF) under one or more
// contributor license agreements. See the NOTICE file distributed
// with this work for additional information regarding copyright
// ownership. The ASF licenses this file to You under the Apache
// License, Version 2.0 (the "License"); you may not use this file
// except in compliance with the License. You may obtain a copy of the
// License at
//
//    http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or
// implied. See the License for the specific language governing
// permissions and limitations under the License.

package httpui

import (
	"strings"
	"sync"
	"time"
)

const (
	loginFailureWindow       = 5 * time.Minute
	loginMaxFailuresPerUser  = 5
	loginMaxFailuresPerIP    = 20
	loginMaxConcurrent       = 8
	loginLimiterMaxTrackKeys = 10000
)

// loginLimiter throttles UI logins. Every login attempt opens a real
// coordinator connection, so failed attempts are counted per username and per
// client IP inside a sliding window, and the number of in-flight attempts is
// capped so login traffic cannot exhaust coordinator connections.
type loginLimiter struct {
	mu       sync.Mutex
	now      func() time.Time
	failures map[string][]time.Time
	inflight chan struct{}
}

func newLoginLimiter() *loginLimiter {
	return &loginLimiter{
		now:      time.Now,
		failures: make(map[string][]time.Time),
		inflight: make(chan struct{}, loginMaxConcurrent),
	}
}

func loginUserKey(username string) string { return "user:" + strings.ToLower(username) }
func loginIPKey(ip string) string         { return "ip:" + ip }

// Allow reports whether a new attempt for username from ip may proceed and,
// if not, how long the caller should wait.
func (l *loginLimiter) Allow(username, ip string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	var retry time.Duration
	for _, check := range []struct {
		key   string
		limit int
	}{
		{loginUserKey(username), loginMaxFailuresPerUser},
		{loginIPKey(ip), loginMaxFailuresPerIP},
	} {
		recent := l.pruneLocked(check.key, now)
		if len(recent) >= check.limit {
			wait := recent[0].Add(loginFailureWindow).Sub(now)
			if wait > retry {
				retry = wait
			}
		}
	}
	return retry <= 0, retry
}

// Acquire reserves one of the concurrent login slots without blocking.
func (l *loginLimiter) Acquire() bool {
	select {
	case l.inflight <- struct{}{}:
		return true
	default:
		return false
	}
}

func (l *loginLimiter) Release() { <-l.inflight }

func (l *loginLimiter) RecordFailure(username, ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if len(l.failures) >= loginLimiterMaxTrackKeys {
		for key := range l.failures {
			if len(l.pruneLocked(key, now)) == 0 {
				delete(l.failures, key)
			}
		}
	}
	for _, key := range []string{loginUserKey(username), loginIPKey(ip)} {
		if _, tracked := l.failures[key]; !tracked && len(l.failures) >= loginLimiterMaxTrackKeys {
			continue
		}
		l.failures[key] = append(l.pruneLocked(key, now), now)
	}
}

// RecordSuccess clears the username's failure count; the IP count is kept so
// one valid account cannot be used to reset guessing against others.
func (l *loginLimiter) RecordSuccess(username string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.failures, loginUserKey(username))
}

func (l *loginLimiter) pruneLocked(key string, now time.Time) []time.Time {
	entries := l.failures[key]
	cutoff := now.Add(-loginFailureWindow)
	keep := 0
	for keep < len(entries) && !entries[keep].After(cutoff) {
		keep++
	}
	entries = entries[keep:]
	if len(entries) == 0 {
		delete(l.failures, key)
		return nil
	}
	l.failures[key] = entries
	return entries
}
