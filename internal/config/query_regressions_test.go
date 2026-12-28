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
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestQueryRegressionsConfigValidate(t *testing.T) {
	assert.NoError(t, DefaultQueryRegressionsConfig().Validate())

	for name, change := range map[string]func(*QueryRegressionsConfig){
		"check_interval":  func(c *QueryRegressionsConfig) { c.CheckInterval = time.Second },
		"recent_window":   func(c *QueryRegressionsConfig) { c.RecentWindow = 0 },
		"baseline_window": func(c *QueryRegressionsConfig) { c.BaselineWindow = 0 },
		"31 days":         func(c *QueryRegressionsConfig) { c.BaselineWindow = 31 * 24 * time.Hour },
		"min_runs":        func(c *QueryRegressionsConfig) { c.MinRuns = 0 },
		"min_slowdown":    func(c *QueryRegressionsConfig) { c.MinSlowdown = -1 },
		"min_factor":      func(c *QueryRegressionsConfig) { c.MinFactor = math.NaN() },
	} {
		cfg := DefaultQueryRegressionsConfig()
		change(&cfg)
		assert.ErrorContains(t, cfg.Validate(), name)
		cfg.Enabled = false
		assert.NoError(t, cfg.Validate(), "a disabled check is not validated")
	}
}
