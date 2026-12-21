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
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWorkloadRulesValidateSafety(t *testing.T) {
	valid := func() WorkloadRuleConfig {
		return WorkloadRuleConfig{ID: "r", Enabled: true, Condition: "query_duration_seconds", Threshold: 60, Action: "terminate_query"}
	}
	check := func(rule WorkloadRuleConfig) error {
		cfg := DefaultWorkloadRulesConfig()
		cfg.Rules = []WorkloadRuleConfig{rule}
		return cfg.NormalizeAndValidate()
	}

	require.NoError(t, check(valid()), "dry-run rule without scope is allowed")

	enforced := valid()
	enforced.Enforce = true
	err := check(enforced)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "scope")
	for _, scope := range []func(*WorkloadRuleConfig){
		func(r *WorkloadRuleConfig) { r.Role = "etl" },
		func(r *WorkloadRuleConfig) { r.Database = "dw" },
		func(r *WorkloadRuleConfig) { r.ResourceGroup = "rg" },
	} {
		scoped := enforced
		scope(&scoped)
		assert.NoError(t, check(scoped))
	}

	idle := valid()
	idle.Condition = "idle_seconds"
	for _, action := range []string{"terminate_query", "move_resource_group"} {
		idle.Action = action
		idle.TargetResourceGroup = "rg"
		err := check(idle)
		require.Error(t, err, action)
		assert.Contains(t, err.Error(), "terminate_session")
	}
	idle.Action = "terminate_session"
	assert.NoError(t, check(idle))
}
