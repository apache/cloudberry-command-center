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

package config

import (
	"fmt"
	"time"
)

type SQLEditorConfig struct {
	Enabled          bool          `config:"enabled" yaml:"enabled" json:"enabled"`
	AllowedRoles     []string      `config:"allowed_roles" yaml:"allowed_roles" json:"allowedRoles"`
	MaxRows          int           `config:"max_rows" yaml:"max_rows" json:"maxRows"`
	StatementTimeout time.Duration `config:"statement_timeout" yaml:"statement_timeout" json:"statementTimeout"`
	HistoryLimit     int           `config:"history_limit" yaml:"history_limit" json:"historyLimit"`
	HistoryFile      string        `config:"history_file" yaml:"history_file" json:"historyFile"`
	WriteRoles       []string      `config:"write_roles" yaml:"write_roles" json:"writeRoles"`
}

func DefaultSQLEditorConfig() SQLEditorConfig {
	return SQLEditorConfig{
		Enabled:          false,
		AllowedRoles:     []string{"admin"},
		MaxRows:          500,
		StatementTimeout: 30 * time.Second,
		HistoryLimit:     100,
		WriteRoles:       []string{"admin"},
	}
}

func (cfg *SQLEditorConfig) NormalizeAndValidate() error {
	if cfg.MaxRows <= 0 {
		cfg.MaxRows = 500
	}
	if cfg.StatementTimeout <= 0 {
		cfg.StatementTimeout = 30 * time.Second
	}
	if cfg.HistoryLimit <= 0 {
		cfg.HistoryLimit = 100
	}
	if len(cfg.AllowedRoles) == 0 {
		cfg.AllowedRoles = []string{"admin"}
	}
	if len(cfg.WriteRoles) == 0 {
		cfg.WriteRoles = []string{"admin"}
	}
	for _, role := range cfg.AllowedRoles {
		if role != "basic" && role != "operator" && role != "admin" {
			return fmt.Errorf("sql_editor.allowed_roles contains invalid role %q", role)
		}
	}
	for _, role := range cfg.WriteRoles {
		if role != "basic" && role != "operator" && role != "admin" {
			return fmt.Errorf("sql_editor.write_roles contains invalid role %q", role)
		}
	}
	if cfg.StatementTimeout > time.Hour {
		return fmt.Errorf("sql_editor.statement_timeout must be <= 1h")
	}
	return nil
}
