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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"

	"github.com/apache/cloudberry-command-center/internal/audit"
	"github.com/apache/cloudberry-command-center/internal/config"
	"github.com/apache/cloudberry-command-center/internal/operations"
	"github.com/apache/cloudberry-command-center/internal/parameters"
)

func TestChangeParameterIsOffByDefault(t *testing.T) {
	log := audit.NewLogger("", 10)
	server := &Server{logger: zap.NewNop().Sugar(), auditLog: log}
	// Other operations are on, but not this one.
	cfg := config.ClusterOperationsConfig{Enabled: true, StateDir: t.TempDir()}
	ops := operations.NewService(cfg, config.PGConfig{}, server.logger, log.Append)
	server.SetOperations(ops)
	server.SetParameters(parameters.NewService(cfg, config.PGConfig{}, ops, func() {}))

	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"work_mem","coordinator":null,"segments":"64MB","hash":"h","confirm":"","reason":""}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	server.withActionAudit("change-parameter", server.handleChangeParameter)(recorder, request)
	assert.Equal(t, http.StatusForbidden, recorder.Code)
	assert.Contains(t, recorder.Body.String(), "parameter_edit_enabled")
	entries := log.List(0)
	if assert.Len(t, entries, 1) {
		assert.Contains(t, entries[0].Target, "work_mem -> coordinator not set, segments 64MB")
	}
}

func TestPreviewParameterNeedsALogin(t *testing.T) {
	server := &Server{logger: zap.NewNop().Sugar()}
	cfg := config.ClusterOperationsConfig{}
	server.SetParameters(parameters.NewService(cfg, config.PGConfig{}, operations.NewService(cfg, config.PGConfig{}, server.logger, nil), func() {}))
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"work_mem"}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	server.handlePreviewParameter(recorder, request)
	assert.Equal(t, http.StatusForbidden, recorder.Code)
}
