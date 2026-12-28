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

package gp

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCalculateMemoryBasis(t *testing.T) {
	basis := calculateMemoryBasis("host", 16*1024*1024*1024, 0, 2, 2, 4)
	assert.Equal(t, 4, basis.MaxActingPrimaries)
	assert.InDelta(t, 4.5294, basis.GPVmemGB, 0.01)
	assert.Equal(t, int64(1159), basis.RecommendedMB)
}

func TestSettingToMB(t *testing.T) {
	sharedBuffers := GpSetting{Name: "shared_buffers", Setting: "4000", Unit: "32kB"}
	value, ok := settingToMB(sharedBuffers, "shared_buffers")
	require.True(t, ok)
	assert.InDelta(t, 125.0, value, 0.01)

	statementMem := GpSetting{Name: "statement_mem", Setting: "128000", Unit: "kB"}
	value, ok = settingToMB(statementMem, "statement_mem")
	require.True(t, ok)
	assert.InDelta(t, 125.0, value, 0.01)

	vmem := GpSetting{Name: "gp_vmem_protect_limit", Setting: "8192", Unit: ""}
	value, ok = settingToMB(vmem, "gp_vmem_protect_limit")
	require.True(t, ok)
	assert.InDelta(t, 8192.0, value, 0.01)
}

func TestBuildVmemCheckCritical(t *testing.T) {
	settings := map[string]GpSetting{
		"gp_vmem_protect_limit": {Name: "gp_vmem_protect_limit", Setting: "8192"},
	}
	basis := calculateMemoryBasis("host", 16*1024*1024*1024, 0, 2, 2, 4)
	checks := buildVmemCheck(settings, []ConfigAdvisorMemoryBasis{basis}, nil)
	require.Len(t, checks, 1)
	assert.Equal(t, "critical", checks[0].Severity)
	assert.Equal(t, "1159 MB", checks[0].Recommended)
	assert.Contains(t, checks[0].Fix, "gpconfig -c gp_vmem_protect_limit -v 1159")
}

func TestBuildVmemCheckUnknownWithoutMemory(t *testing.T) {
	settings := map[string]GpSetting{
		"gp_vmem_protect_limit": {Name: "gp_vmem_protect_limit", Setting: "8192"},
	}
	checks := buildVmemCheck(settings, nil, []string{"sdw1"})
	require.Len(t, checks, 1)
	assert.Equal(t, "unknown", checks[0].Severity)
}

func TestBuildSegmentConsistencyChecks(t *testing.T) {
	primaryByHost := map[string][]int{"sdw1": {0, 1}, "sdw2": {2, 3}}
	params := map[string]map[int]string{}
	for _, definition := range configAdvisorSettings {
		params[definition.Name] = map[int]string{0: "same", 1: "same", 2: "same", 3: "same"}
	}
	coordinator := map[string]GpSetting{"max_connections": {Setting: "250"}}
	checks := buildSegmentConsistencyChecks(coordinator, primaryByHost, params)
	require.Len(t, checks, 1)
	assert.Equal(t, "segment-consistency", checks[0].ID)
	assert.Equal(t, "ok", checks[0].Severity)

	params["statement_mem"][1] = "different"
	checks = buildSegmentConsistencyChecks(coordinator, primaryByHost, params)
	require.Len(t, checks, 1)
	assert.Equal(t, "consistency:statement_mem", checks[0].ID)
	assert.Equal(t, "warning", checks[0].Severity)
}

func TestMaxPromotedOnHostFailureUsesMirrorLayout(t *testing.T) {
	primaryHost := map[int]string{0: "sdw1", 1: "sdw1", 2: "sdw2", 3: "sdw2", 4: "sdw3", 5: "sdw3"}
	// Group mirroring: both mirrors on sdw3 come from sdw1.
	assert.Equal(t, 2, maxPromotedOnHostFailure([]int{0, 1}, primaryHost))
	// Spread mirroring: one mirror from each host, so one failure adds one.
	assert.Equal(t, 1, maxPromotedOnHostFailure([]int{0, 2}, primaryHost))
	assert.Equal(t, 0, maxPromotedOnHostFailure(nil, primaryHost))
}

func TestAdvisorFixIsWhatThePreviewGets(t *testing.T) {
	// gpconfig refuses max_connections when the segments have no more than the coordinator.
	checks := buildMaxConnectionsCheck(map[string]GpSetting{"max_connections": {Setting: "250"}},
		map[string][]int{"sdw1": {0}}, map[string]map[int]string{"max_connections": {0: "200"}})
	assert.Equal(t, "gpconfig -c max_connections -v 750 -m 250", checks[0].Fix)
	assert.Equal(t, &ConfigAdvisorChange{Name: "max_connections", Coordinator: "250", Segments: "750"}, checks[0].Change)

	// Making the segments equal must not change the coordinator.
	checks = buildSegmentConsistencyChecks(map[string]GpSetting{"max_connections": {Setting: "250"}},
		map[string][]int{"sdw1": {0, 1, 2}}, map[string]map[int]string{"max_connections": {0: "750", 1: "750", 2: "500"}})
	assert.Equal(t, "gpconfig -c max_connections -v 750 -m 250", checks[0].Fix)
}
