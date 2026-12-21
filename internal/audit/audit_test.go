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
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoggerRingOrderAndReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	logger := NewLogger(path, 2)
	base := time.Unix(1700000000, 0)
	for i, id := range []string{"1", "2", "3"} {
		require.NoError(t, logger.Append(Entry{ID: id, Time: base.Add(time.Duration(i) * time.Second), Action: "test"}))
	}
	entries := logger.List(10)
	require.Len(t, entries, 2)
	assert.Equal(t, "3", entries[0].ID)
	assert.Equal(t, "2", entries[1].ID)

	reloaded := newLogger(path, 2)
	entries = reloaded.List(10)
	require.Len(t, entries, 2)
	assert.Equal(t, "3", entries[0].ID)
}

func TestNewLoggerReturnsIndependentInstances(t *testing.T) {
	// Sharing is done by passing one instance around, not by a global
	// registry: separate in-memory loggers must not see each other's entries.
	first := NewLogger("", 2)
	second := NewLogger("", 2)
	require.NotSame(t, first, second)
	require.NoError(t, first.Append(Entry{ID: "a", Action: "test"}))
	assert.Len(t, first.List(10), 1)
	assert.Empty(t, second.List(10))
}
