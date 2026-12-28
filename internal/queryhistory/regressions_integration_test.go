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

// Run with a throwaway server, see internal/sink/clickhouse/integration_test.go.
//
//go:build integration

package queryhistory

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"

	"github.com/apache/cloudberry-command-center/internal/config"
	"github.com/apache/cloudberry-command-center/internal/sink/clickhouse"
)

const (
	kindAggregated = "SK_AGGREGATED"
	kindPrecise    = "SK_PRECISE"
)

func idText(id uint64) string { return strconv.FormatUint(id, 10) }

type archivedRun struct {
	cluster, user, status, kind, plan string
	queryID, planID                   uint64
	calls                             int64
	at                                time.Time
	seconds                           float64
}

func TestFindRegressionsIntegration(t *testing.T) {
	addr := os.Getenv("CLOUDBERRY_COMMAND_CENTER_CH_ADDR")
	if addr == "" {
		t.Skip("set CLOUDBERRY_COMMAND_CENTER_CH_ADDR (host:port) to run the ClickHouse integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	admin := config.DefaultClickhouseConfig()
	admin.Addrs, admin.Database, admin.User = []string{addr}, "default", "default"
	admin.AsyncInsert = false
	conn, err := clickhouse.NewClient(ctx, &admin)
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	require.NoError(t, conn.Exec(ctx, "DROP DATABASE IF EXISTS cloudberry_command_center"))
	require.NoError(t, clickhouse.ApplyMigrations(ctx, conn, clickhouse.MigrateOptions{AgentVersion: "integration"}))

	now := time.Now().UTC().Truncate(time.Second)
	batch, err := conn.PrepareBatch(ctx, `INSERT INTO cloudberry_command_center.statements_part
  (cluster_id, collect_time, hostname, sess_id, tm_id, ccnt, query_id, plan_id, query_text, plan_text, user_name,
   database_name, stat_kind, query_status, start_time, end_time, calls, mean_time, total_user_seconds, total_tuplecount)`)
	require.NoError(t, err)
	session := uint64(0)
	add := func(run archivedRun) {
		session++
		if run.cluster == "" {
			run.cluster = "itest"
		}
		if run.user == "" {
			run.user = "app"
		}
		if run.status == "" {
			run.status = "QUERY_STATUS_DONE"
		}
		start := run.at.Add(-time.Duration(run.seconds) * time.Second)
		var calls *int64
		var mean *float64
		if run.kind == kindAggregated {
			nanoseconds := run.seconds * 1e9
			calls, mean = &run.calls, &nanoseconds
			start = run.at.Add(-10 * time.Minute)
		}
		cpu, tuples := float64(max(run.calls, 1))*2, uint64(max(run.calls, 1))*3
		require.NoError(t, batch.Append(run.cluster, run.at, "cdw", session, uint64(0), uint64(1), run.queryID, run.planID,
			"select 'text of the query'", run.plan, run.user, "shop", run.kind, run.status, start, run.at, calls, mean, cpu, tuples))
	}
	// rows adds one row per hour, starting an hour before from.
	rows := func(from time.Time, count int, run archivedRun) {
		for i := range count {
			run.at = from.Add(-time.Duration(i+1) * time.Hour)
			add(run)
		}
	}
	baseline, recent := now.Add(-24*time.Hour), now

	short := func(id, plan uint64, calls int64, seconds float64) archivedRun {
		return archivedRun{kind: kindAggregated, queryID: id, planID: plan, plan: "plan text", calls: calls, seconds: seconds}
	}
	single := func(id, plan uint64, seconds float64) archivedRun {
		return archivedRun{kind: kindPrecise, queryID: id, planID: plan, plan: "plan text", seconds: seconds}
	}

	// Larger than a signed 64-bit integer, as real ids are.
	const samePlan, changedPlan = uint64(17004124556005180274), uint64(16185286662013663351)
	rows(baseline, 10, short(samePlan, 1, 10, 2))
	rows(baseline, 1, short(samePlan, 1, 1, 500)) // one outlier changes no median
	rows(recent, 10, short(samePlan, 1, 10, 8))

	oldPlan, newPlan := short(changedPlan, 1, 5, 1), short(changedPlan, 2, 5, 6)
	oldPlan.plan, newPlan.plan = "Index Scan", "Seq Scan"
	rows(baseline, 10, oldPlan)
	rows(recent, 10, newPlan)

	const fewWithNewPlan = 3
	rows(baseline, 10, short(fewWithNewPlan, 1, 10, 1))
	rows(recent, 10, short(fewWithNewPlan, 1, 10, 1))
	rows(recent.Add(-time.Minute), 1, short(fewWithNewPlan, 2, 6, 9))

	const long = 4
	rows(baseline, 6, single(long, 1, 10))
	rows(recent, 6, single(long, 1, 30))

	unreported := map[uint64]string{
		10: "not slower", 11: "too few runs before", 12: "too few runs now", 13: "slower by milliseconds only",
		14: "slower by less than the factor", 15: "slower within the rounding of a second", 16: "system user",
		17: "failed runs", 18: "another cluster", 19: "faster",
	}
	pair := func(before, now archivedRun, runsBefore, runsNow int) {
		rows(baseline, runsBefore, before)
		rows(recent, runsNow, now)
	}
	pair(short(10, 1, 5, 3), short(10, 2, 5, 3), 10, 10)
	pair(single(11, 1, 10), single(11, 1, 100), 4, 10)
	pair(single(12, 1, 10), single(12, 1, 100), 10, 4)
	pair(short(13, 1, 500, 0.010), short(13, 1, 500, 0.200), 10, 10)
	pair(short(14, 1, 5, 10), short(14, 1, 5, 14), 10, 10)
	pair(single(15, 1, 2), single(15, 1, 3), 10, 10)
	system, systemNow := single(16, 1, 10), single(16, 1, 100)
	system.user, systemNow.user = "gpadmin", "gpadmin"
	pair(system, systemNow, 10, 10)
	failed := single(17, 1, 100)
	failed.status = "QUERY_STATUS_ERROR"
	pair(single(17, 1, 10), failed, 10, 10)
	other, otherNow := single(18, 1, 10), single(18, 1, 100)
	other.cluster, otherNow.cluster = "other", "other"
	pair(other, otherNow, 10, 10)
	pair(single(19, 1, 100), single(19, 2, 10), 10, 10)
	pair(short(0, 0, 5, 1), short(0, 0, 5, 60), 10, 10) // "Other queries"
	require.NoError(t, batch.Send())

	cfg, err := config.DefaultConfig()
	require.NoError(t, err)
	cfg.ClusterID = "itest"
	cfg.Writers.Targets = append(cfg.Writers.Targets, config.WriterTarget{
		Type: "clickhouse", Enabled: true, Addrs: []string{addr}, Database: "cloudberry_command_center", User: "default",
	})
	history := NewService(cfg)
	defer func() { _ = history.Close() }()
	monitor := NewRegressionMonitor(cfg, history, zaptest.NewLogger(t).Sugar())
	require.NotNil(t, monitor)
	require.True(t, monitor.check(ctx))
	report, err := monitor.Latest()
	require.NoError(t, err)
	assert.False(t, report.Truncated)

	found := map[string]Regression{}
	for _, q := range report.Queries {
		found[q.QueryID] = q
	}
	for id, reason := range unreported {
		assert.NotContains(t, found, idText(id), reason)
	}
	require.Len(t, report.Queries, 4)

	same := found[idText(samePlan)]
	assert.Equal(t, "app", same.User)
	assert.Equal(t, "shop", same.Database)
	assert.Equal(t, "select 'text of the query'", same.QueryText)
	assert.Equal(t, WindowStats{Runs: 100, MedianSeconds: 8, P95Seconds: 8, CPUSeconds: 2, Rows: 3}, same.Recent)
	assert.Equal(t, 2.0, same.Baseline.MedianSeconds)
	assert.EqualValues(t, 101, same.Baseline.Runs)
	assert.Equal(t, 4.0, same.Factor)
	assert.False(t, same.PlanChanged)
	assert.False(t, same.NewPlanOnly)

	changed := found[idText(changedPlan)]
	assert.True(t, changed.PlanChanged)
	assert.Equal(t, "1", changed.BaselinePlanID)
	assert.Equal(t, "2", changed.RecentPlanID)
	assert.Equal(t, 6.0, changed.Factor)

	few := found["3"]
	assert.True(t, few.NewPlanOnly)
	assert.True(t, few.PlanChanged)
	assert.EqualValues(t, 6, few.Recent.Runs, "only the runs with the new plan")
	assert.Equal(t, 9.0, few.Recent.MedianSeconds)
	assert.Len(t, few.Plans, 2)

	assert.Equal(t, 3.0, found["4"].Factor)

	detail, err := monitor.Detail(ctx, "app", "shop", idText(changedPlan))
	require.NoError(t, err)
	assert.Equal(t, "Index Scan", detail.BaselineRuns.PlanText)
	assert.Equal(t, "Seq Scan", detail.RecentRuns.PlanText)
	require.Len(t, detail.RecentRuns.Runs, maxExampleRuns)
	assert.Equal(t, "2", detail.RecentRuns.Runs[0].PlanID)
	assert.True(t, detail.RecentRuns.Runs[0].CollectTime.After(detail.RecentRuns.Runs[1].CollectTime), "newest first")

	_, err = monitor.Detail(ctx, "app", "shop", "10")
	assert.ErrorIs(t, err, ErrNotFound)
}
