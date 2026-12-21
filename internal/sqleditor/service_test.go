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

package sqleditor

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"go.uber.org/zap"

	"github.com/apache/cloudberry-command-center/internal/config"
)

func TestWriteRolesAndHistoryPersistence(t *testing.T) {
	cfg := config.DefaultSQLEditorConfig()
	cfg.HistoryFile = filepath.Join(t.TempDir(), "sql_history.json")
	service := NewService(cfg, config.PGConfig{}, zap.NewNop().Sugar())
	if !service.CanWrite("admin") || service.CanWrite("operator") || service.CanWrite("basic") {
		t.Fatal("default write role should only be admin")
	}
	service.mu.Lock()
	service.histories["alice"] = []HistoryEntry{{
		ID: "sql-1", Database: "postgres", SQL: "select 1", Explain: "none",
		ReadOnly: true, Success: true, RowCount: 1, ExecutedAt: time.Unix(1700000000, 0),
	}}
	service.mu.Unlock()
	if err := service.saveHistory(); err != nil {
		t.Fatal(err)
	}
	reloaded := NewService(cfg, config.PGConfig{}, zap.NewNop().Sugar())
	entries := reloaded.History("alice")
	if len(entries) != 1 || entries[0].SQL != "select 1" {
		t.Fatalf("history did not reload: %+v", entries)
	}
	if got := reloaded.History("bob"); len(got) != 0 {
		t.Fatalf("history leaked across users: %+v", got)
	}
}

func TestDefaultSQLEditorRequiresExplicitOptIn(t *testing.T) {
	cfg := config.DefaultSQLEditorConfig()
	if cfg.Enabled {
		t.Fatal("SQL editor should be disabled by default")
	}
	service := NewService(cfg, config.PGConfig{}, zap.NewNop().Sugar())
	if !service.CanUse("admin") || service.CanUse("operator") || service.CanUse("basic") {
		t.Fatal("default SQL editor access should be limited to admin")
	}
}

func TestExecuteRejectsRoleOutsideAllowedRoles(t *testing.T) {
	cfg := config.DefaultSQLEditorConfig()
	cfg.Enabled = true
	service := NewService(cfg, config.PGConfig{}, zap.NewNop().Sugar())
	_, err := service.Execute(
		context.Background(),
		"alice",
		"basic",
		ExecuteRequest{Database: "postgres", SQL: "select 1"},
	)
	if !errors.Is(err, ErrEditorForbidden) {
		t.Fatalf("expected ErrEditorForbidden, got %v", err)
	}
}

func TestNormalizeExplainAndJSONValue(t *testing.T) {
	if got, err := normalizeExplain(""); err != nil || got != "none" {
		t.Fatalf("empty explain = %q, %v", got, err)
	}
	if _, err := normalizeExplain("bogus"); err == nil {
		t.Fatal("bogus explain should be rejected")
	}
	value := jsonValue([]byte("abc"))
	if value != "abc" {
		t.Fatalf("jsonValue([]byte) = %#v", value)
	}
}

func TestTruncateUTF8KeepsWholeCharacters(t *testing.T) {
	text := "select '数据库'"
	for limit := 0; limit <= len(text); limit++ {
		got := truncateUTF8(text, limit)
		if len(got) > limit || !utf8.ValidString(got) || !strings.HasPrefix(text, got) {
			t.Fatalf("truncateUTF8(%d) = %q", limit, got)
		}
	}
	if got := truncateUTF8(text, len(text)); got != text {
		t.Fatalf("no truncation expected, got %q", got)
	}
}

func TestHistoryCapsStoredSQL(t *testing.T) {
	cfg := config.DefaultSQLEditorConfig()
	cfg.HistoryFile = filepath.Join(t.TempDir(), "history.json")
	service := NewService(cfg, config.PGConfig{}, zap.NewNop().Sugar())
	long := strings.Repeat("x", maxHistorySQLBytes+100)
	service.addHistory("alice", ExecuteRequest{Database: "db", SQL: long}, Result{}, nil)
	entries := service.History("alice")
	if len(entries) != 1 || len(entries[0].SQL) != maxHistorySQLBytes {
		t.Fatalf("history SQL not capped: %d entries", len(entries))
	}
	reloaded := NewService(cfg, config.PGConfig{}, zap.NewNop().Sugar())
	if got := reloaded.History("alice"); len(got) != 1 {
		t.Fatalf("history not persisted: %+v", got)
	}
}

func TestConcurrentHistorySavesKeepNewestEntries(t *testing.T) {
	cfg := config.DefaultSQLEditorConfig()
	cfg.HistoryFile = filepath.Join(t.TempDir(), "history.json")
	service := NewService(cfg, config.PGConfig{}, zap.NewNop().Sugar())
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			service.addHistory("alice", ExecuteRequest{Database: "db", SQL: fmt.Sprintf("select %d", i)}, Result{}, nil)
		}(i)
	}
	wg.Wait()
	reloaded := NewService(cfg, config.PGConfig{}, zap.NewNop().Sugar())
	if got := len(reloaded.History("alice")); got != 20 {
		t.Fatalf("persisted %d entries, want 20", got)
	}
}
