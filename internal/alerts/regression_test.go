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

package alerts

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/apache/cloudberry-command-center/internal/config"
)

func TestQueryRegressionRule(t *testing.T) {
	cfg := config.DefaultAlertsConfig()
	snapshot := Snapshot{Regressions: []RegressionSample{
		{QueryID: "17", User: "app", Database: "shop", BaselineSeconds: 1.2, RecentSeconds: 6, Factor: 5, Runs: 40, PlanChanged: true},
		{QueryID: "18", User: "app", Database: "shop", BaselineSeconds: 10, RecentSeconds: 19, Factor: 1.9, Runs: 40},
	}}
	findings := EvaluateSnapshot(snapshot, cfg)
	require.Len(t, findings, 1, "the second query is below the threshold")
	assert.Equal(t, "query_regression:database=shop user=app query_id=17", findings[0].Fingerprint)
	assert.Equal(t, "Query 17 runs 5.0 times as long as before", findings[0].Title)
	assert.Equal(t, "median 6.0s, was 1.2s; 40 recent runs; the plan changed too", findings[0].Detail)
	assert.Empty(t, findings[0].QueryText)

	snapshot.UnavailableRules = []string{"query_regression"}
	assert.Empty(t, EvaluateSnapshot(snapshot, cfg))
}

func TestQueryRegressionAlertResolvesOnlyWhenTheListIsComplete(t *testing.T) {
	cfg := config.DefaultAlertsConfig()
	cfg.ResolveFor = 0
	service := NewService(cfg, nil)
	now := time.Now()
	evaluate := func(snapshot Snapshot) int {
		now = now.Add(time.Minute)
		snapshot.Time = now
		require.NoError(t, service.Evaluate(snapshot))
		return len(service.Snapshot().Active)
	}
	slower := []RegressionSample{{QueryID: "17", User: "app", Database: "shop", Factor: 5}}
	assert.Equal(t, 1, evaluate(Snapshot{Regressions: slower}))
	assert.Equal(t, 1, evaluate(Snapshot{UnavailableRules: []string{"query_regression"}}), "the check failed")
	assert.Equal(t, 1, evaluate(Snapshot{RegressionsTruncated: true}), "the query may be in the part that was cut")
	assert.Equal(t, 0, evaluate(Snapshot{}))
}

func TestFormatRunTimeKeepsMilliseconds(t *testing.T) {
	assert.Equal(t, "0ms", formatRunTime(0))
	assert.Equal(t, "4.33ms", formatRunTime(0.004325))
	assert.Equal(t, "930ms", formatRunTime(0.93))
	assert.Equal(t, "1.2s", formatRunTime(1.24))
}
