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
	"strings"
	"time"
)

type WorkloadRuleConfig struct {
	ID                  string        `config:"id" yaml:"id" json:"id"`
	Name                string        `config:"name" yaml:"name" json:"name"`
	Enabled             bool          `config:"enabled" yaml:"enabled" json:"enabled"`
	Condition           string        `config:"condition" yaml:"condition" json:"condition"`
	Threshold           float64       `config:"threshold" yaml:"threshold" json:"threshold"`
	For                 time.Duration `config:"for" yaml:"for" json:"for"`
	Role                string        `config:"role" yaml:"role" json:"role"`
	Database            string        `config:"database" yaml:"database" json:"database"`
	ResourceGroup       string        `config:"resource_group" yaml:"resource_group" json:"resourceGroup"`
	Action              string        `config:"action" yaml:"action" json:"action"`
	TargetResourceGroup string        `config:"target_resource_group" yaml:"target_resource_group" json:"targetResourceGroup"`
	Enforce             bool          `config:"enforce" yaml:"enforce" json:"enforce"`
	// IncludeSuperusers lets the rule match sessions of superuser roles.
	// Off by default: rules never act on superuser sessions unless this is
	// set explicitly.
	IncludeSuperusers bool `config:"include_superusers" yaml:"include_superusers" json:"includeSuperusers"`
}

type WorkloadRulesConfig struct {
	Enabled            bool                 `config:"enabled" yaml:"enabled" json:"enabled"`
	EvaluationInterval time.Duration        `config:"evaluation_interval" yaml:"evaluation_interval" json:"evaluationInterval"`
	HistoryLimit       int                  `config:"history_limit" yaml:"history_limit" json:"historyLimit"`
	StateFile          string               `config:"state_file" yaml:"state_file" json:"stateFile"`
	Rules              []WorkloadRuleConfig `config:"rules" yaml:"rules" json:"rules"`
}

func DefaultWorkloadRulesConfig() WorkloadRulesConfig {
	return WorkloadRulesConfig{Enabled: true, EvaluationInterval: 15 * time.Second, HistoryLimit: 200}
}

func (cfg *WorkloadRulesConfig) NormalizeAndValidate() error {
	if cfg.EvaluationInterval <= 0 {
		cfg.EvaluationInterval = 15 * time.Second
	}
	if cfg.HistoryLimit <= 0 {
		cfg.HistoryLimit = 200
	}
	seen := make(map[string]struct{}, len(cfg.Rules))
	for i := range cfg.Rules {
		rule := &cfg.Rules[i]
		rule.ID = strings.TrimSpace(rule.ID)
		if rule.ID == "" {
			return fmt.Errorf("workload_rules.rules[%d].id is required", i)
		}
		if _, exists := seen[rule.ID]; exists {
			return fmt.Errorf("workload_rules duplicate rule id %q", rule.ID)
		}
		seen[rule.ID] = struct{}{}
		if strings.TrimSpace(rule.Name) == "" {
			rule.Name = rule.ID
		}
		switch rule.Condition {
		case "idle_seconds", "query_duration_seconds", "query_spill_bytes":
		default:
			return fmt.Errorf("workload_rules.%s unknown condition %q", rule.ID, rule.Condition)
		}
		if rule.Threshold <= 0 {
			return fmt.Errorf("workload_rules.%s threshold must be > 0", rule.ID)
		}
		if rule.For < 0 {
			return fmt.Errorf("workload_rules.%s for must be >= 0", rule.ID)
		}
		switch rule.Action {
		case "terminate_query", "terminate_session", "move_resource_group":
		default:
			return fmt.Errorf("workload_rules.%s unknown action %q", rule.ID, rule.Action)
		}
		if rule.Action == "move_resource_group" && strings.TrimSpace(rule.TargetResourceGroup) == "" {
			return fmt.Errorf("workload_rules.%s target_resource_group is required for move_resource_group", rule.ID)
		}
		// Idle sessions have no running query, so query actions would target
		// query 0/0.
		if rule.Condition == "idle_seconds" && rule.Action != "terminate_session" {
			return fmt.Errorf("workload_rules.%s condition idle_seconds only supports action terminate_session", rule.ID)
		}
		if rule.Enforce && strings.TrimSpace(rule.Role) == "" && strings.TrimSpace(rule.Database) == "" &&
			strings.TrimSpace(rule.ResourceGroup) == "" {
			return fmt.Errorf("workload_rules.%s enforce requires at least one scope field (role, database or resource_group)", rule.ID)
		}
	}
	return nil
}
