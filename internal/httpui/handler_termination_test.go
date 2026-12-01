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
	"time"

	"github.com/apache/cloudberry-command-center/internal/coordinator"
	"github.com/apache/cloudberry-command-center/internal/gp"
	ygrpc "github.com/apache/cloudberry-command-center/internal/grpc"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestBulkTerminationNoMatchesReturns404(t *testing.T) {
	logger := zap.NewNop().Sugar()
	s, mux := newTestMux()
	s.actionServer = &ygrpc.ActionsServer{
		Logger: logger, Timeout: time.Second,
		BackgroundStorage: &coordinator.BackgroundStorage{SessionStorage: gp.NewSessionsStorage(logger, nil, nil)},
	}
	r := httptest.NewRequest(http.MethodPost, "/api/action/terminate-sessions", strings.NewReader(`{"database":"no-such-database"}`))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	require.Equal(t, http.StatusNotFound, w.Code)
	require.Contains(t, w.Body.String(), "no matching sessions found")
}
