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

package queryhistory

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/apache/cloudberry-command-center/internal/config"
)

func TestRegressionMonitorNeedsAnArchive(t *testing.T) {
	cfg, err := config.DefaultConfig()
	require.NoError(t, err)
	assert.Nil(t, NewRegressionMonitor(cfg, NewService(cfg), nil))

	assert.NotNil(t, NewRegressionMonitor(cfg, &Service{}, nil))
	cfg.QueryRegressions.Enabled = false
	assert.Nil(t, NewRegressionMonitor(cfg, &Service{}, nil))
}

func TestRegressionMonitorKeepsTheLastReport(t *testing.T) {
	cfg, err := config.DefaultConfig()
	require.NoError(t, err)
	monitor := NewRegressionMonitor(cfg, &Service{}, zap.NewNop().Sugar())
	want := &RegressionReport{Queries: []Regression{{QueryID: "1"}}}
	failure := errors.New("clickhouse is down")
	monitor.find = func(context.Context, time.Time) (*RegressionReport, error) { return nil, failure }

	report, err := monitor.Latest()
	assert.Nil(t, report, "no check has run")
	assert.NoError(t, err)

	assert.False(t, monitor.check(t.Context()))
	report, err = monitor.Latest()
	assert.Nil(t, report)
	assert.ErrorIs(t, err, failure)

	monitor.find = func(context.Context, time.Time) (*RegressionReport, error) { return want, nil }
	assert.True(t, monitor.check(t.Context()))
	report, err = monitor.Latest()
	assert.Equal(t, want, report)
	assert.NoError(t, err)

	monitor.find = func(context.Context, time.Time) (*RegressionReport, error) { return nil, failure }
	assert.False(t, monitor.check(t.Context()))
	report, err = monitor.Latest()
	assert.Equal(t, want, report, "the older report stays")
	assert.ErrorIs(t, err, failure)

	_, err = monitor.Detail(t.Context(), "app", "shop", "2")
	assert.ErrorIs(t, err, ErrNotFound)
}

// planRow builds the row of a query from the runs and median of its plans.
func planRow(allSlower uint8, oldMedian, newMedian float64, plans ...PlanStats) regressionRow {
	row := regressionRow{
		QueryID: "7", UserName: "app", DatabaseName: "shop", AllSlower: allSlower,
		OldTimes: []float64{oldMedian, oldMedian}, NewTimes: []float64{newMedian, newMedian},
	}
	for _, plan := range plans {
		row.PlanIDs = append(row.PlanIDs, plan.PlanID)
		row.PlanOldRuns = append(row.PlanOldRuns, plan.Baseline.Runs)
		row.PlanNewRuns = append(row.PlanNewRuns, plan.Recent.Runs)
		row.PlanOldTimes = append(row.PlanOldTimes, []float64{plan.Baseline.MedianSeconds, 0})
		row.PlanNewTimes = append(row.PlanNewTimes, []float64{plan.Recent.MedianSeconds, 0})
		row.PlanOldSums = append(row.PlanOldSums, []float64{float64(plan.Baseline.Runs) * 2, 0, 0, 0})
		row.PlanNewSums = append(row.PlanNewSums, []float64{float64(plan.Recent.Runs) * 3, 0, 0, 0})
		slower := uint8(0)
		if plan.Baseline.Runs == 0 && plan.Recent.MedianSeconds > 2*oldMedian {
			slower = 1
		}
		row.PlanSlower = append(row.PlanSlower, slower)
	}
	return row
}

func planRuns(id string, oldRuns uint64, oldMedian float64, newRuns uint64, newMedian float64) PlanStats {
	return PlanStats{
		PlanID:   id,
		Baseline: WindowStats{Runs: oldRuns, MedianSeconds: oldMedian},
		Recent:   WindowStats{Runs: newRuns, MedianSeconds: newMedian},
	}
}

func TestRegressionComparesTheMainPlans(t *testing.T) {
	same := planRow(1, 2, 6, planRuns("a", 90, 2, 60, 6), planRuns("b", 10, 2, 40, 6)).regression()
	assert.False(t, same.PlanChanged, "plan a has the most runs in both windows")
	assert.Equal(t, 3.0, same.Factor)
	assert.EqualValues(t, 100, same.Baseline.Runs)
	assert.Equal(t, 2.0, same.Baseline.CPUSeconds)
	assert.Equal(t, 3.0, same.Recent.CPUSeconds)

	changed := planRow(1, 2, 6, planRuns("a", 90, 2, 40, 2), planRuns("b", 10, 2, 60, 6)).regression()
	assert.True(t, changed.PlanChanged)
	assert.Equal(t, "a", changed.BaselinePlanID)
	assert.Equal(t, "b", changed.RecentPlanID)
	assert.False(t, changed.NewPlanOnly)
}

func TestRegressionOfANewPlanWithFewRuns(t *testing.T) {
	q := planRow(0, 2, 2, planRuns("a", 90, 2, 80, 2), planRuns("b", 0, 0, 20, 10)).regression()
	assert.True(t, q.NewPlanOnly)
	assert.True(t, q.PlanChanged)
	assert.Equal(t, "b", q.RecentPlanID)
	assert.EqualValues(t, 20, q.Recent.Runs)
	assert.Equal(t, 5.0, q.Factor)
}

func TestRegressionLimitsTheListedPlans(t *testing.T) {
	plans := []PlanStats{planRuns("old", 5, 1, 0, 0)}
	for id := 'a'; id < 'a'+20; id++ {
		plans = append(plans, planRuns(string(id), 1, 1, 9, 5))
	}
	q := planRow(1, 1, 5, plans...).regression()
	assert.Len(t, q.Plans, maxRegressionPlans)
	assert.ElementsMatch(t, []string{q.BaselinePlanID, q.RecentPlanID}, []string{q.Plans[0].PlanID, q.Plans[1].PlanID})
	assert.Equal(t, "old", q.BaselinePlanID)
}
