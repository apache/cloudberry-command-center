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
	"net/http"
	"time"

	"github.com/apache/cloudberry-command-center/internal/gp"
	"github.com/apache/cloudberry-command-center/internal/parameters"
)

// handleGetConfigAdvisor handles GET /api/config-advisor.
func (s *Server) handleGetConfigAdvisor(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !s.grpcServerReady(w) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()

	hostMemory, err := s.grpcServer.GetHostMemoryInfo()
	if err != nil {
		s.logger.Warnf("Config Advisor host memory unavailable: %v", err)
		hostMemory = nil
	}
	report, err := gp.GetConfigAdvisorReport(ctx, hostMemory)
	if err != nil {
		s.logger.Errorf("UI GetConfigAdvisorReport error: %v", err)
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	for i, check := range report.Checks {
		if check.Change != nil && !parameters.Editable(check.Change.Name) {
			report.Checks[i].Change = nil
		}
	}
	writeJSON(w, http.StatusOK, report)
}

// handleGetHostConfigAdvisor handles GET /api/config-advisor/os. It combines
// the agents' OS snapshots with host memory data.
func (s *Server) handleGetHostConfigAdvisor(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !s.grpcServerReady(w) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	hostOS, err := s.grpcServer.GetHostOSConfigs()
	if err != nil {
		s.logger.Warnf("Config Advisor host OS snapshots unavailable: %v", err)
		hostOS = nil
	}
	hostMemory, err := s.grpcServer.GetHostMemoryInfo()
	if err != nil {
		s.logger.Warnf("Config Advisor host memory unavailable: %v", err)
		hostMemory = nil
	}
	report, err := gp.GetHostConfigAdvisorReport(ctx, hostOS, hostMemory)
	if err != nil {
		s.logger.Errorf("UI GetHostConfigAdvisorReport error: %v", err)
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, report)
}
