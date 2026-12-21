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
	"fmt"
	"net/http"
	"time"

	"github.com/apache/cloudberry-command-center/internal/gp"
	"github.com/apache/cloudberry-command-center/internal/storage"
)

type storageResponse struct {
	*gp.StorageOverview
	HostDisks      []*storage.HostFilesystemInfo `json:"hostDisks"`
	HostDisksError string                        `json:"hostDisksError,omitempty"`
}

// handleGetStorage handles GET /api/storage. Add ?refresh=true to reload
// the catalog snapshot and start a new background skew run.
func (s *Server) handleGetStorage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !s.grpcServerReady(w) {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()

	opts := gp.StorageOptions{
		SkewMaxTables: gp.DefaultSkewMaxTables,
		Refresh:       r.URL.Query().Get("refresh") == "true" || r.URL.Query().Get("refresh") == "1",
	}
	if s.recommendationService != nil {
		opts.SkewMaxTables = s.recommendationService.Config().SkewMaxTables
	}
	overview, err := gp.GetStorageOverview(ctx, opts)
	if errors.Is(err, context.DeadlineExceeded) {
		// The snapshot keeps loading in the background; a retry picks it up.
		writeJSONError(w, http.StatusServiceUnavailable, "storage overview is still being collected; retry in a moment")
		return
	}
	if err != nil {
		s.logger.Errorf("UI GetStorageOverview error: %v", err)
		writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("error: %v", err))
		return
	}

	response := storageResponse{
		StorageOverview: overview,
		HostDisks:       make([]*storage.HostFilesystemInfo, 0),
	}
	hostDisks, err := s.grpcServer.GetHostFilesystems()
	if err != nil {
		s.logger.Warnf("UI GetHostFilesystems error (storage queries still available): %v", err)
		response.HostDisksError = err.Error()
	} else if hostDisks != nil {
		response.HostDisks = hostDisks
	}

	writeJSON(w, http.StatusOK, response)
}
