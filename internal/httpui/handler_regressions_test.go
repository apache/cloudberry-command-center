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
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/apache/cloudberry-command-center/internal/config"
	"github.com/apache/cloudberry-command-center/internal/queryhistory"
)

type fakeRegressions struct {
	report *queryhistory.RegressionReport
	err    error
}

func (f fakeRegressions) Config() config.QueryRegressionsConfig {
	return config.DefaultQueryRegressionsConfig()
}

func (f fakeRegressions) Latest() (*queryhistory.RegressionReport, error) { return f.report, f.err }

func (f fakeRegressions) Detail(_ context.Context, user, database, queryID string) (*queryhistory.RegressionDetail, error) {
	if f.err != nil {
		return nil, f.err
	}
	if user != "app" || database != "shop" || queryID != "17004124556005180274" {
		return nil, queryhistory.ErrNotFound
	}
	return &queryhistory.RegressionDetail{Regression: queryhistory.Regression{QueryID: queryID}}, nil
}

func getRegressions(t *testing.T, server *Server, path string) *httptest.ResponseRecorder {
	t.Helper()
	server.logger = zap.NewNop().Sugar()
	mux := http.NewServeMux()
	server.RegisterRoutes(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestRegressionsList(t *testing.T) {
	list := func(server *Server) regressionsResponse {
		rec := getRegressions(t, server, "/api/history/regressions")
		require.Equal(t, http.StatusOK, rec.Code)
		var body regressionsResponse
		require.NoError(t, json.NewDecoder(rec.Body).Decode(&body))
		return body
	}

	without := list(&Server{})
	assert.False(t, without.Available)
	assert.Contains(t, without.Message, "ClickHouse")

	off := list(&Server{history: &queryhistory.Service{}})
	assert.False(t, off.Available)
	assert.Contains(t, off.Message, "query_regressions.enabled")

	pending := list(&Server{regressions: fakeRegressions{}})
	assert.True(t, pending.Available)
	assert.Nil(t, pending.Report)
	assert.Equal(t, 5, pending.Settings.MinRuns)

	report := &queryhistory.RegressionReport{Queries: []queryhistory.Regression{{QueryID: "17004124556005180274"}}}
	failed := list(&Server{regressions: fakeRegressions{report: report, err: errors.New("no answer")}})
	assert.Equal(t, "no answer", failed.Error)
	assert.Len(t, failed.Report.Queries, 1, "the older report is still shown")
}

func TestRegressionDetail(t *testing.T) {
	const path = "/api/history/regression?user=app&database=shop&query_id="
	server := &Server{regressions: fakeRegressions{}}
	assert.Equal(t, http.StatusOK, getRegressions(t, server, path+"17004124556005180274").Code)
	assert.Equal(t, http.StatusNotFound, getRegressions(t, server, path+"1").Code)
	assert.Equal(t, http.StatusBadRequest, getRegressions(t, server, "/api/history/regression?user=app").Code)
	assert.Equal(t, http.StatusServiceUnavailable, getRegressions(t, &Server{}, path+"1").Code)
	broken := &Server{regressions: fakeRegressions{err: errors.New("no answer")}}
	assert.Equal(t, http.StatusInternalServerError, getRegressions(t, broken, path+"1").Code)
}
