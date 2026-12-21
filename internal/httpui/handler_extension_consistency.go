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
	"fmt"
	"net/http"
	"time"

	pbm "github.com/apache/cloudberry-command-center/api/proto/agent_coordinator"
)

type ExtensionConsistencyCheckResult struct {
	ExtensionName     string            `json:"extensionName"`
	IsConsistent      bool              `json:"isConsistent"`
	CheckStatus       string            `json:"checkStatus"` // not_checked | consistent | inconsistent
	VersionsByHost    map[string]string `json:"versionsByHost"`
	InconsistentHosts []string          `json:"inconsistentHosts"`
	Databases         []string          `json:"databases"` // which databases have this extension
	RequiresRestart   bool              `json:"requiresRestart"`
	InPreloadLibs     bool              `json:"inPreloadLibs"`
}

type ExtensionConsistencyResponse struct {
	Checked bool                              `json:"checked"`
	Results []ExtensionConsistencyCheckResult `json:"results"`
	Summary struct {
		TotalExtensions    int `json:"totalExtensions"`
		CheckedCount       int `json:"checkedCount"`
		ConsistentCount    int `json:"consistentCount"`
		InconsistentCount  int `json:"inconsistentCount"`
		MissingOnSomeHosts int `json:"missingOnSomeHosts"`
	} `json:"summary"`
}

// handleGetExtensionConsistency handles GET /api/extensions/consistency-check
// This checks whether extensions are consistently installed across all hosts
func (s *Server) handleGetExtensionConsistency(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	if !s.grpcServerReady(w) {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	// Get extensions from all databases
	req := &pbm.GetGPExtensionsReq{}
	resp, err := s.grpcServer.GetGPExtensions(ctx, req)
	if err != nil {
		s.logger.Errorf("UI GetGPExtensions error: %v", err)
		writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("error: %v", err))
		return
	}

	// Build a map of extensions and their hosts
	extensionMap := make(map[string]*ExtensionConsistencyCheckResult)
	for _, db := range resp.GetDatabases() {
		for _, ext := range db.GetExtensions() {
			if _, ok := extensionMap[ext.GetName()]; !ok {
				extensionMap[ext.GetName()] = &ExtensionConsistencyCheckResult{
					ExtensionName:     ext.GetName(),
					VersionsByHost:    make(map[string]string),
					Databases:         make([]string, 0),
					InconsistentHosts: make([]string, 0),
				}
			}
			result := extensionMap[ext.GetName()]
			result.Databases = append(result.Databases, db.GetDatabaseName())
		}
	}

	// The response only contains coordinator-side metadata. Do not claim a
	// cluster-wide consistency result until segment hosts are actually compared.
	results := make([]ExtensionConsistencyCheckResult, 0, len(extensionMap))
	for name, result := range extensionMap {
		result.ExtensionName = name
		result.IsConsistent = false
		result.CheckStatus = "not_checked"
		results = append(results, *result)
	}

	response := ExtensionConsistencyResponse{
		Results: results,
	}
	response.Summary.TotalExtensions = len(results)
	response.Summary.CheckedCount = 0
	response.Summary.ConsistentCount = 0
	response.Summary.InconsistentCount = 0

	writeJSON(w, http.StatusOK, response)
}
