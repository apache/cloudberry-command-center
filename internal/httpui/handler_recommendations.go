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

	"github.com/apache/cloudberry-command-center/internal/gp"
)

type recommendationsResponse struct {
	*gp.RecommendationSnapshot
	FromCache bool `json:"fromCache"`
}

// handleGetRecommendations handles GET /api/recommendations. Add
// ?refresh=true to bypass the cache and recompute immediately.
func (s *Server) handleGetRecommendations(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.recommendationService == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "recommendations service is not configured")
		return
	}

	force := r.URL.Query().Get("refresh") == "true" || r.URL.Query().Get("refresh") == "1"
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	snapshot, fromCache, err := s.recommendationService.Get(ctx, force)
	if errors.Is(err, context.DeadlineExceeded) {
		// The scan keeps running in the background; a retry picks it up.
		writeJSONError(w, http.StatusServiceUnavailable, "recommendations are still being collected; retry in a moment")
		return
	}
	if err != nil {
		s.logger.Errorf("UI GetRecommendations error: %v", err)
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, recommendationsResponse{RecommendationSnapshot: snapshot, FromCache: fromCache})
}
