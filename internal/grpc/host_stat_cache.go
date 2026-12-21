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

package grpc

import (
	"context"
	"sync"
	"time"
)

const (
	// hostOSConfigTTL bounds how often the agent rereads OS settings and
	// scans /proc for postgres limits. These change rarely.
	hostOSConfigTTL = 5 * time.Minute
	// hostOSConfigLoadTimeout bounds one OS config refresh.
	hostOSConfigLoadTimeout = 10 * time.Second
	// pxfStatusTTL bounds how often the agent probes the local PXF actuator.
	pxfStatusTTL = time.Minute
	// pxfProbeTimeout bounds one full PXF probe (all actuator calls).
	pxfProbeTimeout = 3 * time.Second
)

// ttlCache holds one value refreshed at most once per ttl. Only one refresh
// runs at a time. While a refresh runs, callers get the previous value right
// away; only the very first callers wait, and they stop waiting when their
// context ends. The zero value is ready to use.
type ttlCache[T any] struct {
	mu         sync.Mutex
	value      T
	hasValue   bool
	expires    time.Time
	refreshing chan struct{}

	// now is replaced in tests.
	now func() time.Time
}

func (c *ttlCache[T]) clock() time.Time {
	if c.now != nil {
		return c.now()
	}
	return time.Now()
}

// get returns the cached value, starting a refresh with load when it is
// missing or older than ttl. load runs in its own goroutine with a context
// that keeps ctx values but has its own deadline (loadTimeout), so one
// cancelled caller does not cancel a refresh that others wait for.
func (c *ttlCache[T]) get(ctx context.Context, ttl, loadTimeout time.Duration, load func(context.Context) T) (T, bool) {
	c.mu.Lock()
	if c.hasValue && c.clock().Before(c.expires) {
		value := c.value
		c.mu.Unlock()
		return value, true
	}
	done := c.refreshing
	if done == nil {
		done = make(chan struct{})
		c.refreshing = done
		go c.refresh(ctx, ttl, loadTimeout, load, done)
	}
	if c.hasValue {
		// Serve the stale value; the refresh finishes in the background.
		value := c.value
		c.mu.Unlock()
		return value, true
	}
	c.mu.Unlock()

	select {
	case <-done:
	case <-ctx.Done():
		var zero T
		return zero, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.value, c.hasValue
}

func (c *ttlCache[T]) refresh(ctx context.Context, ttl, loadTimeout time.Duration, load func(context.Context) T, done chan struct{}) {
	loadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), loadTimeout)
	defer cancel()
	value := load(loadCtx)

	c.mu.Lock()
	c.value = value
	c.hasValue = true
	c.expires = c.clock().Add(ttl)
	c.refreshing = nil
	c.mu.Unlock()
	close(done)
}
