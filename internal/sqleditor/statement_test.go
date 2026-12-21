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
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/apache/cloudberry-command-center/internal/config"
)

func TestHasMultipleStatements(t *testing.T) {
	tests := []struct {
		sql  string
		want bool
	}{
		{"SELECT 1", false},
		{"SELECT 1;", false},
		{"SELECT 1 ;  -- done\n", false},
		{"SELECT 1; /* trailing */", false},
		{"SELECT 1; DROP TABLE x", true},
		{"SELECT 1;DROP TABLE x;", true},
		{"SELECT 1; ; ", true},
		{"SELECT ';' AS semi", false},
		{"SELECT 'it''s; fine'", false},
		{`SELECT E'a\'; b'`, false},
		{`SELECT "odd;name" FROM t`, false},
		{"SELECT $$ a; b $$", false},
		{"SELECT $fn$ a; b $fn$; DELETE FROM t", true},
		{"SELECT a$b FROM t; SELECT 2", true},
		{"PREPARE p AS SELECT $1; EXECUTE p(1)", true},
		{"-- comment; with semicolon\nSELECT 1", false},
		{"/* outer /* inner; */ still; */ SELECT 1", false},
		{"SELECT 1 -- ; DROP TABLE x", false},
	}
	for _, test := range tests {
		assert.Equal(t, test.want, HasMultipleStatements(test.sql), test.sql)
	}
}

func TestExecuteRejectsMultipleStatements(t *testing.T) {
	cfg := config.DefaultSQLEditorConfig()
	cfg.Enabled = true
	service := NewService(cfg, config.PGConfig{}, zap.NewNop().Sugar())
	_, err := service.Execute(context.Background(), "alice", "admin", ExecuteRequest{Database: "postgres", SQL: "SELECT 1; DROP TABLE x"})
	require.ErrorIs(t, err, ErrInvalidRequest)
	assert.Contains(t, err.Error(), "one statement")
	// Rejected before any database work, so nothing lands in history.
	assert.Empty(t, service.History("alice"))
}

func TestAuditSummary(t *testing.T) {
	sql := "/* harmless report */\n-- nothing to see\n  DROP   TABLE important"
	sum := sha256.Sum256([]byte(sql))
	summary := AuditSummary(sql)
	assert.Contains(t, summary, "sql_sha256="+hex.EncodeToString(sum[:]))
	assert.Contains(t, summary, fmt.Sprintf("sql_len=%d", len(sql)))
	assert.True(t, strings.HasSuffix(summary, "sql=DROP TABLE important"), summary)

	long := "SELECT '" + strings.Repeat("数据", 200) + "'"
	summary = AuditSummary(long)
	assert.True(t, utf8.ValidString(summary), "preview must not split a character")
	preview := summary[strings.Index(summary, "sql=")+4:]
	assert.Equal(t, auditPreviewRunes+1, utf8.RuneCountInString(preview))
	assert.True(t, strings.HasSuffix(preview, "…"))
}
