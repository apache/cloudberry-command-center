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

// QueryRegressionsConfig controls the search for archived queries that became
// slower. It needs an enabled ClickHouse writer target.
type QueryRegressionsConfig struct {
	Enabled bool `config:"enabled" yaml:"enabled"`
	// CheckInterval is how often the archive is compared.
	CheckInterval time.Duration `config:"check_interval" yaml:"check_interval"`
	// RecentWindow ends now; BaselineWindow is the time right before it.
	RecentWindow   time.Duration `config:"recent_window" yaml:"recent_window"`
	BaselineWindow time.Duration `config:"baseline_window" yaml:"baseline_window"`
	// MinRuns is needed in both windows.
	MinRuns int `config:"min_runs" yaml:"min_runs"`
	// The median must grow by MinSlowdown and to MinFactor times the old one.
	MinSlowdown time.Duration `config:"min_slowdown" yaml:"min_slowdown"`
	MinFactor   float64       `config:"min_factor" yaml:"min_factor"`
}

// maxRegressionRange limits how much of the archive one check reads.
const maxRegressionRange = 31 * 24 * time.Hour

func DefaultQueryRegressionsConfig() QueryRegressionsConfig {
	return QueryRegressionsConfig{
		Enabled:        true,
		CheckInterval:  time.Hour,
		RecentWindow:   24 * time.Hour,
		BaselineWindow: 7 * 24 * time.Hour,
		MinRuns:        5,
		MinSlowdown:    time.Second,
		MinFactor:      1.5,
	}
}

func (cfg QueryRegressionsConfig) Validate() error {
	if !cfg.Enabled {
		return nil
	}
	if cfg.CheckInterval < time.Minute {
		return fmt.Errorf("query_regressions.check_interval must be at least 1m")
	}
	if cfg.RecentWindow < time.Minute || cfg.BaselineWindow < time.Minute {
		return fmt.Errorf("query_regressions.recent_window and baseline_window must be at least 1m")
	}
	if cfg.RecentWindow+cfg.BaselineWindow > maxRegressionRange {
		return fmt.Errorf("query_regressions.recent_window and baseline_window must not exceed 31 days together")
	}
	if cfg.MinRuns < 1 {
		return fmt.Errorf("query_regressions.min_runs must be > 0")
	}
	if cfg.MinSlowdown < 0 {
		return fmt.Errorf("query_regressions.min_slowdown must be >= 0")
	}
	if !(cfg.MinFactor > 1) {
		return fmt.Errorf("query_regressions.min_factor must be > 1")
	}
	return nil
}
