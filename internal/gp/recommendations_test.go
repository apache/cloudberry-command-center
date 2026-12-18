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

	"github.com/apache/cloudberry-command-center/internal/config"
)

func recommendationKinds(items []Recommendation) []string {
	result := make([]string, 0, len(items))
	for _, item := range items {
		result = append(result, item.Kind)
	}
	return result
}

func TestClassifyRecommendationsHeap(t *testing.T) {
	table := recTableStats{
		OID: 1, Schema: "public", Table: "orders", RelKind: "r",
		RelTuples: 4500, LiveTuples: 4500, DeadTuples: 2099,
	}
	items := classifyRecommendations(
		"demo", table,
		recSizeRow{TableBytes: 557056},
		recBloatRow{ActualPages: 10, ExpectedPages: 7},
		"", recAOHiddenRow{}, 2.2,
		config.DefaultRecommendationsConfig(),
	)
	require.Len(t, items, 1)
	assert.Equal(t, "VACUUM", items[0].Kind)
	assert.Contains(t, items[0].Suggestion, "VACUUM")
	assert.Greater(t, items[0].Score, 100.0)
}

func TestClassifyRecommendationsAnalyzeAndSkew(t *testing.T) {
	table := recTableStats{
		OID: 2, Schema: "public", Table: "events", RelKind: "r",
		RelTuples: 20000, LiveTuples: 20000,
	}
	items := classifyRecommendations(
		"demo", table,
		recSizeRow{TableBytes: 5 * 1024 * 1024},
		recBloatRow{}, "", recAOHiddenRow{}, 190.0,
		config.DefaultRecommendationsConfig(),
	)
	kinds := recommendationKinds(items)
	assert.ElementsMatch(t, []string{"ANALYZE", "SKEW"}, kinds)
	for _, item := range items {
		assert.NotEmpty(t, item.Suggestion)
		assert.NotEmpty(t, item.Reason)
		assert.NotEmpty(t, item.Measurements)
	}
}

func TestClassifyRecommendationsAOHiddenRows(t *testing.T) {
	table := recTableStats{
		OID: 3, Schema: "public", Table: "ao_events", RelKind: "r",
		RelTuples: 2000, LiveTuples: 1400, DeadTuples: 600,
	}
	items := classifyRecommendations(
		"demo", table,
		recSizeRow{TableBytes: 736608},
		recBloatRow{}, "", recAOHiddenRow{HiddenRows: 600, TotalRows: 2000}, 0,
		config.DefaultRecommendationsConfig(),
	)
	require.Len(t, items, 1)
	assert.Equal(t, "VACUUM", items[0].Kind)
	assert.Contains(t, items[0].Reason, "hidden rows")
}

func TestClassifyRecommendationsZeroThresholdsDisable(t *testing.T) {
	table := recTableStats{
		OID: 4, Schema: "public", Table: "never_analyzed", RelKind: "r",
		RelTuples: -1, LiveTuples: 100,
	}
	items := classifyRecommendations(
		"demo", table,
		recSizeRow{TableBytes: 10 * 1024 * 1024},
		recBloatRow{}, "", recAOHiddenRow{}, 100,
		config.RecommendationsConfig{},
	)
	assert.Empty(t, items)
}
