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
	"errors"
	"net/http"
	"time"

	"github.com/apache/cloudberry-command-center/internal/config"
	"github.com/apache/cloudberry-command-center/internal/queryhistory"
)

const regressionsDisabledMessage = "The check for slower queries is turned off. Set query_regressions.enabled: true and restart the coordinator."

type regressionMonitor interface {
	Config() config.QueryRegressionsConfig
	Latest() (*queryhistory.RegressionReport, error)
	Detail(ctx context.Context, user, database, queryID string) (*queryhistory.RegressionDetail, error)
}

type regressionSettings struct {
	CheckIntervalSeconds float64 `json:"checkIntervalSeconds"`
	MinRuns              int     `json:"minRuns"`
	MinSlowdownSeconds   float64 `json:"minSlowdownSeconds"`
	MinFactor            float64 `json:"minFactor"`
}

type regressionsResponse struct {
	Available bool   `json:"available"`
	Message   string `json:"message,omitempty"`
	// Error is why the last check failed; Report is then an older one or null.
	Error    string                         `json:"error,omitempty"`
	Settings *regressionSettings            `json:"settings,omitempty"`
	Report   *queryhistory.RegressionReport `json:"report"`
}

// handleGetRegressions handles GET /api/history/regressions.
func (s *Server) handleGetRegressions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.regressions == nil {
		message := regressionsDisabledMessage
		if s.history == nil {
			message = historyNotConfiguredMessage
		}
		writeJSON(w, http.StatusOK, regressionsResponse{Message: message})
		return
	}
	cfg := s.regressions.Config()
	response := regressionsResponse{Available: true, Settings: &regressionSettings{
		CheckIntervalSeconds: cfg.CheckInterval.Seconds(),
		MinRuns:              cfg.MinRuns,
		MinSlowdownSeconds:   cfg.MinSlowdown.Seconds(),
		MinFactor:            cfg.MinFactor,
	}}
	report, err := s.regressions.Latest()
	if err != nil {
		response.Error = err.Error()
	}
	response.Report = report
	writeJSON(w, http.StatusOK, response)
}

// handleGetRegression handles GET /api/history/regression.
func (s *Server) handleGetRegression(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.regressions == nil {
		writeJSONError(w, http.StatusServiceUnavailable, historyNotConfiguredMessage)
		return
	}
	q := r.URL.Query()
	if q.Get("user") == "" || q.Get("database") == "" || q.Get("query_id") == "" {
		writeJSONError(w, http.StatusBadRequest, "user, database and query_id are required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	detail, err := s.regressions.Detail(ctx, q.Get("user"), q.Get("database"), q.Get("query_id"))
	if errors.Is(err, queryhistory.ErrNotFound) {
		writeJSONError(w, http.StatusNotFound, "the last check did not find this query to be slower")
		return
	}
	if err != nil {
		s.logger.Errorf("UI query regression detail error: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "error: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, detail)
}
