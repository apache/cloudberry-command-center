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

	"github.com/apache/cloudberry-command-center/internal/operations"
	"github.com/apache/cloudberry-command-center/internal/parameters"
)

// SetParameters attaches the service that changes database parameters.
func (s *Server) SetParameters(service *parameters.Service) { s.parameters = service }

func (s *Server) parametersReady(w http.ResponseWriter) bool {
	if s.parameters == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "changing parameters is not initialized")
		return false
	}
	return true
}

// handleGetParameterChanges returns what can be changed, what waits for a
// restart, and the changes so far.
func (s *Server) handleGetParameterChanges(w http.ResponseWriter, r *http.Request) {
	if !s.parametersReady(w) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	writeJSON(w, http.StatusOK, s.parameters.Overview(ctx))
}

func (s *Server) handleGetParameter(w http.ResponseWriter, r *http.Request) {
	if !s.parametersReady(w) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	current, err := s.parameters.Get(ctx, r.URL.Query().Get("name"))
	if err != nil {
		s.writeOperationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, current)
}

func (s *Server) handlePreviewParameter(w http.ResponseWriter, r *http.Request) {
	var request parameters.Request
	if !s.parametersReady(w) || !validateActionRequest(w, r) || !decodeJSONBodyStrict(w, r, &request) {
		return
	}
	// It opens a session with the value, so somebody must be logged in.
	if _, ok := authIdentityFromContext(r.Context()); !ok {
		writeJSONError(w, http.StatusForbidden, "a preview needs auth.enabled in the config file")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	preview, _, err := s.parameters.Prepare(ctx, request)
	if err != nil {
		s.writeOperationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, preview)
}

type changeParameterRequest struct {
	parameters.Request
	Hash    string `json:"hash"`
	Confirm string `json:"confirm"`
	Reason  string `json:"reason"`
}

func (s *Server) handleChangeParameter(w http.ResponseWriter, r *http.Request) {
	recordActionItems(w, []actionItem{{target: "parameter", status: http.StatusBadRequest}})
	var request changeParameterRequest
	if !s.parametersReady(w) || !s.operationsReady(w) || !validateActionRequest(w, r) || !decodeJSONBodyStrict(w, r, &request) {
		return
	}
	target := request.Name + " -> " + request.String()
	if !s.parameters.Enabled() {
		writeJSONError(w, http.StatusForbidden, parameters.ErrDisabled.Error())
		recordActionItems(w, []actionItem{{target: target, status: http.StatusForbidden}})
		return
	}
	s.startOperation(w, r, s.parameters.Kind(), target, func(ctx context.Context) (operations.Spec, error) {
		preview, spec, err := s.parameters.Prepare(ctx, request.Request)
		if err != nil {
			return operations.Spec{}, err
		}
		if err = preview.Check(request.Hash, request.Confirm); err != nil {
			return operations.Spec{}, err
		}
		spec.Reason = request.Reason
		return spec, nil
	})
}
