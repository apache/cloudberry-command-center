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

package httpcsv

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	authn "github.com/apache/cloudberry-command-center/internal/auth"
)

func TestWithSessionAuth(t *testing.T) {
	manager := authn.NewManager("csv-test-secret", time.Hour)
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})
	handler := WithSessionAuth(next, manager, "cc_session")

	tests := []struct {
		name   string
		setup  func(*http.Request)
		status int
	}{
		{name: "no token", status: http.StatusUnauthorized},
		{
			name: "invalid token",
			setup: func(r *http.Request) {
				r.AddCookie(&http.Cookie{Name: "cc_session", Value: "not-a-token"})
			},
			status: http.StatusUnauthorized,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/csv/sessions", nil)
			if test.setup != nil {
				test.setup(req)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != test.status {
				t.Fatalf("status = %d, want %d", rec.Code, test.status)
			}
			if rec.Code == http.StatusUnauthorized && rec.Header().Get("WWW-Authenticate") == "" {
				t.Fatal("missing WWW-Authenticate on 401")
			}
		})
	}

	token, err := manager.Issue("viewer", authn.RoleBasic)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name  string
		setup func(*http.Request)
	}{
		{
			name: "session cookie",
			setup: func(r *http.Request) {
				r.AddCookie(&http.Cookie{Name: "cc_session", Value: token})
			},
		},
		{
			name: "bearer token",
			setup: func(r *http.Request) {
				r.Header.Set("Authorization", "Bearer "+token)
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/csv/sessions", nil)
			test.setup(req)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK || rec.Body.String() != "ok" {
				t.Fatalf("status = %d body = %q, want 200 ok", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestWithSessionAuthRejectsRevokedSession(t *testing.T) {
	manager := authn.NewManager("csv-test-secret", time.Hour)
	handler := WithSessionAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}), manager, "cc_session")
	token, err := manager.Issue("viewer", authn.RoleBasic)
	if err != nil {
		t.Fatal(err)
	}
	manager.RevokeToken(token)
	req := httptest.NewRequest(http.MethodGet, "/csv/sessions", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 after logout", rec.Code)
	}
}
