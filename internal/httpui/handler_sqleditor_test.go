// Licensed to the Apache Software Foundation (ASF) under one or more
// contributor license agreements. See the NOTICE file distributed
// with this work for additional information regarding copyright
// ownership. The ASF licenses this file to You under the Apache
// License, Version 2.0 (the "License"); you may not use this file
// except in compliance with the License. You may obtain a copy of
// the License at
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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"

	authn "github.com/apache/cloudberry-command-center/internal/auth"
	"github.com/apache/cloudberry-command-center/internal/config"
	"github.com/apache/cloudberry-command-center/internal/sqleditor"
)

func sqlEditorTestServer() *Server {
	cfg := config.DefaultSQLEditorConfig()
	cfg.Enabled = true
	cfg.AllowedRoles = []string{"admin"}
	cfg.WriteRoles = []string{"admin"}
	cfg.StatementTimeout = 30 * time.Second
	s := newTestServer()
	s.SetSQLEditorService(sqleditor.NewService(cfg, config.PGConfig{}, zap.NewNop().Sugar()))
	return s
}

func withTestSQLIdentity(r *http.Request, role authn.Role) *http.Request {
	identity := &authn.Identity{
		Username:  "alice",
		Role:      role,
		ExpiresAt: time.Now().Add(time.Hour),
	}
	return r.WithContext(withAuthIdentity(r.Context(), identity))
}

func TestSQLEditorEndpointsRejectDisallowedRole(t *testing.T) {
	s := sqlEditorTestServer()
	for name, call := range map[string]func(http.ResponseWriter, *http.Request){
		"meta":    s.handleGetSQLMeta,
		"history": s.handleGetSQLHistory,
	} {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/sql/"+name, nil)
			req = withTestSQLIdentity(req, authn.RoleBasic)
			rec := httptest.NewRecorder()
			call(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("%s: status = %d, want %d; body=%s", name, rec.Code, http.StatusForbidden, rec.Body.String())
			}
		})
	}
}

func TestSQLAuditTargetHashesFullStatement(t *testing.T) {
	target := sqlAuditTarget(sqleditor.ExecuteRequest{Database: " db1 ", SQL: "-- hidden\nDELETE FROM t"})
	if !strings.HasPrefix(target, "database=db1 sql_sha256=") || !strings.HasSuffix(target, "sql=DELETE FROM t") {
		t.Fatalf("unexpected audit target %q", target)
	}
}

func TestSQLExecuteHidesConnectionDetails(t *testing.T) {
	cfg := config.DefaultSQLEditorConfig()
	cfg.Enabled = true
	s := newTestServer()
	// Nothing listens on port 1: the connection fails at once.
	s.SetSQLEditorService(sqleditor.NewService(cfg, config.PGConfig{
		Addrs: []string{"127.0.0.1:1"}, DB: "postgres", User: "secret_user",
	}, zap.NewNop().Sugar()))

	body := strings.NewReader(`{"database":"postgres","sql":"select 1"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/sql/execute", body)
	req.Header.Set("Content-Type", "application/json")
	req = withTestSQLIdentity(req, authn.RoleAdmin)
	rec := httptest.NewRecorder()
	s.handleSQLExecute(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503; body=%s", rec.Code, rec.Body.String())
	}
	for _, leaked := range []string{"127.0.0.1", "secret_user"} {
		if strings.Contains(rec.Body.String(), leaked) {
			t.Fatalf("response leaks %q: %s", leaked, rec.Body.String())
		}
	}
}
