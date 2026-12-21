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

// handleDatabaseTree handles GET /api/databases/tree. Add ?refresh=true to
// bypass the short-lived cache.
func (s *Server) handleDatabaseTree(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !s.grpcServerReady(w) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	refresh := r.URL.Query().Get("refresh") == "true" || r.URL.Query().Get("refresh") == "1"
	tree, err := gp.GetDatabaseTree(ctx, refresh)
	if err != nil {
		s.logger.Errorf("UI GetDatabaseTree error: %v", err)
		// The detail (host, port, user) stays in the server log.
		writeJSONError(w, http.StatusInternalServerError, "failed to read the database tree")
		return
	}
	writeJSON(w, http.StatusOK, tree)
}

// handleTableDetail handles GET /api/databases/table?database=&schema=&table=.
func (s *Server) handleTableDetail(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !s.grpcServerReady(w) {
		return
	}
	query := r.URL.Query()
	database := query.Get("database")
	schema := query.Get("schema")
	table := query.Get("table")
	if database == "" || schema == "" || table == "" {
		writeJSONError(w, http.StatusBadRequest, "database, schema and table are required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	detail, err := gp.GetTableDetail(ctx, database, schema, table)
	if errors.Is(err, gp.ErrTableNotFound) {
		writeJSONError(w, http.StatusNotFound, "table not found")
		return
	}
	if err != nil {
		s.logger.Errorf("UI GetTableDetail error: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "failed to read the table detail")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"table": detail})
}
