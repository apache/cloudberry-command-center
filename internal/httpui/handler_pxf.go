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
	"github.com/apache/cloudberry-command-center/internal/storage"
)

type pxfOverviewResponse struct {
	GeneratedAt time.Time                    `json:"generatedAt"`
	Hosts       []*storage.HostPXFStatusInfo `json:"hosts"`
	HostsError  string                       `json:"hostsError,omitempty"`
	Activity    *gp.PXFActivityReport        `json:"activity"`
}

// handleGetPXF handles GET /api/pxf. It combines the local agent actuator
// probes with pxf_stat_activity from a database where the pxf extension is
// installed.
func (s *Server) handleGetPXF(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !s.grpcServerReady(w) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()

	response := pxfOverviewResponse{
		GeneratedAt: time.Now(),
		Hosts:       make([]*storage.HostPXFStatusInfo, 0),
	}
	hosts, err := s.grpcServer.GetHostPXFStatuses()
	if err != nil {
		s.logger.Warnf("UI GetHostPXFStatuses error: %v", err)
		response.HostsError = err.Error()
	} else if hosts != nil {
		response.Hosts = hosts
	}
	activity, err := gp.GetPXFActivity(ctx)
	if err != nil {
		s.logger.Errorf("UI GetPXFActivity error: %v", err)
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	response.Activity = activity
	writeJSON(w, http.StatusOK, response)
}
