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

package sqleditor

import "time"

type ExecuteRequest struct {
	Database   string `json:"database"`
	SQL        string `json:"sql"`
	Explain    string `json:"explain"`
	AllowWrite bool   `json:"allowWrite"`
	Limit      int    `json:"limit,omitempty"`
}

type Result struct {
	Database   string   `json:"database"`
	SQL        string   `json:"sql"`
	Explain    string   `json:"explain"`
	ReadOnly   bool     `json:"readOnly"`
	Columns    []string `json:"columns"`
	Rows       [][]any  `json:"rows"`
	RowCount   int      `json:"rowCount"`
	Limit      int      `json:"limit"`
	Truncated  bool     `json:"truncated"`
	CommandTag string   `json:"commandTag"`
	DurationMs int64    `json:"durationMs"`
}

type Meta struct {
	Enabled                 bool     `json:"enabled"`
	Databases               []string `json:"databases"`
	DefaultDatabase         string   `json:"defaultDatabase"`
	MaxRows                 int      `json:"maxRows"`
	StatementTimeoutSeconds float64  `json:"statementTimeoutSeconds"`
	CanWrite                bool     `json:"canWrite"`
	WriteRoles              []string `json:"writeRoles"`
	AllowedRoles            []string `json:"allowedRoles"`
}

type HistoryEntry struct {
	ID         string    `json:"id"`
	Database   string    `json:"database"`
	SQL        string    `json:"sql"`
	Explain    string    `json:"explain"`
	ReadOnly   bool      `json:"readOnly"`
	Success    bool      `json:"success"`
	Error      string    `json:"error,omitempty"`
	RowCount   int       `json:"rowCount"`
	Truncated  bool      `json:"truncated"`
	DurationMs int64     `json:"durationMs"`
	ExecutedAt time.Time `json:"executedAt"`
}

type HistoryResponse struct {
	Entries []HistoryEntry `json:"entries"`
}
