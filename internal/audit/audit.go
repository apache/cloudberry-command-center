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

package audit

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type Entry struct {
	ID       string    `json:"id"`
	Time     time.Time `json:"time"`
	User     string    `json:"user"`
	Role     string    `json:"role"`
	Action   string    `json:"action"`
	Target   string    `json:"target"`
	Outcome  string    `json:"outcome"`
	Status   int       `json:"status"`
	ClientIP string    `json:"clientIp"`
}

// Logger keeps a bounded in-memory audit ring and optionally appends each
// entry as one JSON line. The ring is preloaded from the file on startup.
type Logger struct {
	mu      sync.Mutex
	entries []Entry
	limit   int
	path    string
}

// NewLogger returns a logger that keeps the latest limit entries in memory and,
// when path is set, appends every entry to that file. Create it once and pass
// the same instance to every component that records actions, so UI actions and
// background actions (for example workload rules) end up in one audit log.
func NewLogger(path string, limit int) *Logger {
	if limit <= 0 {
		limit = 1000
	}
	return newLogger(path, limit)
}

func newLogger(path string, limit int) *Logger {
	logger := &Logger{limit: limit, path: path, entries: make([]Entry, 0, limit)}
	logger.load()
	return logger
}

func (l *Logger) load() {
	if l.path == "" {
		return
	}
	file, err := os.Open(l.path)
	if err != nil {
		return
	}
	defer func() { _ = file.Close() }()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		var entry Entry
		if err := json.Unmarshal(scanner.Bytes(), &entry); err != nil {
			continue
		}
		l.entries = append(l.entries, entry)
		if len(l.entries) > l.limit {
			l.entries = l.entries[len(l.entries)-l.limit:]
		}
	}
}

func (l *Logger) Append(entry Entry) error {
	if l == nil {
		return nil
	}
	if entry.Time.IsZero() {
		entry.Time = time.Now()
	}
	if entry.ID == "" {
		entry.ID = fmt.Sprintf("%d", entry.Time.UnixNano())
	}

	l.mu.Lock()
	l.entries = append(l.entries, entry)
	if len(l.entries) > l.limit {
		l.entries = l.entries[len(l.entries)-l.limit:]
	}
	path := l.path
	l.mu.Unlock()

	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("create audit directory: %w", err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return fmt.Errorf("open audit log: %w", err)
	}
	defer func() { _ = file.Close() }()
	data, err := json.Marshal(entry)
	if err != nil {
		return fmt.Errorf("encode audit entry: %w", err)
	}
	if _, err := file.Write(append(data, '\n')); err != nil {
		return fmt.Errorf("write audit log: %w", err)
	}
	return nil
}

func (l *Logger) List(limit int) []Entry {
	if l == nil {
		return []Entry{}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if limit <= 0 || limit > l.limit {
		limit = l.limit
	}
	count := len(l.entries)
	if count > limit {
		count = limit
	}
	result := make([]Entry, 0, count)
	for i := len(l.entries) - 1; i >= len(l.entries)-count; i-- {
		result = append(result, l.entries[i])
	}
	return result
}
