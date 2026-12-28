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
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/apache/cloudberry-command-center/internal/config"
)

const (
	// maxRegressions limits one report, maxRegressionPlans the plans listed
	// per query and maxExampleRuns the runs listed per window.
	maxRegressions     = 50
	maxRegressionPlans = 10
	maxExampleRuns     = 5

	regressionTimeout = 90 * time.Second
	regressionRetry   = 5 * time.Minute

	// prefer_column_name_to_alias: the lists select toString(query_id) under
	// the name of the column, and the conditions need the number.
	regressionSettings = " SETTINGS prefer_column_name_to_alias = 1, max_execution_time = 60, max_memory_usage = 1000000000, max_threads = 2, max_rows_to_read = 200000000"
)

// WindowStats describes the runs of a query in one time window. CPU, spill,
// rows and disk reads are averages per run.
type WindowStats struct {
	Runs          uint64  `json:"runs"`
	MedianSeconds float64 `json:"medianSeconds"`
	P95Seconds    float64 `json:"p95Seconds"`
	CPUSeconds    float64 `json:"cpuSeconds"`
	SpillBytes    float64 `json:"spillBytes"`
	DiskReadBytes float64 `json:"diskReadBytes"`
	Rows          float64 `json:"rows"`
}

// PlanStats compares the runs of a query with one plan.
type PlanStats struct {
	PlanID   string      `json:"planId"`
	Baseline WindowStats `json:"baseline"`
	Recent   WindowStats `json:"recent"`
}

// Regression is a query that takes longer than it did in the baseline window.
type Regression struct {
	QueryID   string      `json:"queryId"`
	User      string      `json:"user"`
	Database  string      `json:"database"`
	QueryText string      `json:"queryText"`
	Baseline  WindowStats `json:"baseline"`
	Recent    WindowStats `json:"recent"`
	Factor    float64     `json:"factor"`
	// NewPlanOnly means that Recent covers only the runs with RecentPlanID, a
	// plan the baseline does not have. All runs together are not slower yet.
	NewPlanOnly bool `json:"newPlanOnly"`
	// The plan with the most runs of each window.
	BaselinePlanID string      `json:"baselinePlanId"`
	RecentPlanID   string      `json:"recentPlanId"`
	PlanChanged    bool        `json:"planChanged"`
	Plans          []PlanStats `json:"plans"`
}

// RegressionReport is the result of one check. The baseline window runs from
// BaselineFrom to RecentFrom, the recent one from RecentFrom to To.
type RegressionReport struct {
	BaselineFrom time.Time    `json:"baselineFrom"`
	RecentFrom   time.Time    `json:"recentFrom"`
	To           time.Time    `json:"to"`
	Truncated    bool         `json:"truncated"`
	Queries      []Regression `json:"queries"`
}

// RegressionRuns has the archived plan and the newest runs of one window.
type RegressionRuns struct {
	PlanText string         `json:"planText"`
	Runs     []QuerySummary `json:"runs"`
}

// RegressionDetail adds plans and example runs to a Regression.
type RegressionDetail struct {
	Regression
	BaselineRuns RegressionRuns `json:"baselineRuns"`
	RecentRuns   RegressionRuns `json:"recentRuns"`
}

// RegressionMonitor compares the archive in the background and keeps the last
// report, so neither a page view nor an alert evaluation scans the archive.
type RegressionMonitor struct {
	cfg       config.QueryRegressionsConfig
	history   *Service
	clusterID string
	log       *zap.SugaredLogger
	find      func(ctx context.Context, now time.Time) (*RegressionReport, error)

	mu     sync.Mutex
	report *RegressionReport
	err    error
}

// NewRegressionMonitor returns nil when there is no archive or the check is off.
func NewRegressionMonitor(cfg *config.Config, history *Service, log *zap.SugaredLogger) *RegressionMonitor {
	if history == nil || !cfg.QueryRegressions.Enabled {
		return nil
	}
	m := &RegressionMonitor{cfg: cfg.QueryRegressions, history: history, clusterID: cfg.ClusterID, log: log}
	m.find = func(ctx context.Context, now time.Time) (*RegressionReport, error) {
		return m.history.findRegressions(ctx, m.cfg, m.clusterID, now)
	}
	return m
}

// Run checks the archive until ctx is cancelled.
func (m *RegressionMonitor) Run(ctx context.Context) {
	for {
		wait := m.cfg.CheckInterval
		if !m.check(ctx) {
			wait = min(wait, regressionRetry)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

func (m *RegressionMonitor) check(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, regressionTimeout)
	defer cancel()
	report, err := m.find(ctx, time.Now())
	m.mu.Lock()
	defer m.mu.Unlock()
	m.err = err
	if err != nil {
		m.log.Warnf("query regression check failed: %v", err)
		return false
	}
	m.report = report
	return true
}

// Config returns the settings of the check.
func (m *RegressionMonitor) Config() config.QueryRegressionsConfig { return m.cfg }

// Latest returns the last report, nil before the first one, and the error of
// the last check if it failed.
func (m *RegressionMonitor) Latest() (*RegressionReport, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.report, m.err
}

// Detail reads the plans and example runs of a query in the last report.
func (m *RegressionMonitor) Detail(ctx context.Context, user, database, queryID string) (*RegressionDetail, error) {
	report, _ := m.Latest()
	if report == nil {
		return nil, ErrNotFound
	}
	index := slices.IndexFunc(report.Queries, func(q Regression) bool {
		return q.User == user && q.Database == database && q.QueryID == queryID
	})
	if index < 0 {
		return nil, ErrNotFound
	}
	query := report.Queries[index]
	detail := &RegressionDetail{Regression: query}
	var err error
	if detail.BaselineRuns, err = m.history.regressionRuns(ctx, m.clusterID, query, query.BaselinePlanID, report.BaselineFrom, report.RecentFrom); err != nil {
		return nil, err
	}
	if detail.RecentRuns, err = m.history.regressionRuns(ctx, m.clusterID, query, query.RecentPlanID, report.RecentFrom, report.To); err != nil {
		return nil, err
	}
	return detail, nil
}

// comparableRuns selects the finished runs of the queries that can be
// compared. The archive holds no separate time for waiting, and needs none
// for a wait before the start: start_time is when the execution began, after
// the statement got its table locks and its place in the resource queue.
const comparableRuns = `cluster_id = ? AND collect_time >= ? AND collect_time < ?
    AND query_id != 0 AND ifNull(query_status, '') = 'QUERY_STATUS_DONE' AND ` + systemUserFilter

// findRegressionsSQL needs the table name and takes the arguments of
// findRegressions.
//
// A row of kind SK_AGGREGATED stands for many short runs and has their mean
// time in nanoseconds, so it counts with the weight of its calls. Other rows
// are single runs; their times are archived in whole seconds, which makes a
// duration wrong by up to one second. rounding takes that second off before a
// query counts as slower.
const findRegressionsSQL = `
WITH
  ? AS min_runs, ? AS min_slowdown, ? AS min_factor,
  (old, new, rounding) -> toUInt8(new - rounding >= greatest(old * min_factor, old + min_slowdown)) AS is_slower
SELECT
  user_name, database_name, toString(query_id) AS query_id,
  quantilesExactWeightedMerge(0.5, 0.95)(old_state) AS old_times,
  quantilesExactWeightedMerge(0.5, 0.95)(new_state) AS new_times,
  is_slower(old_times[1], new_times[1], max(rounding)) AS all_slower,
  groupArray(toString(plan_id)) AS plan_ids,
  groupArray(old_runs) AS plan_old_runs,
  groupArray(new_runs) AS plan_new_runs,
  groupArray(finalizeAggregation(old_state)) AS plan_old_times,
  groupArray(finalizeAggregation(new_state)) AS plan_new_times,
  groupArray(old_sums) AS plan_old_sums,
  groupArray(new_sums) AS plan_new_sums,
  arrayMap((runs_before, runs, times) ->
      toUInt8(runs_before = 0 AND runs >= min_runs) * is_slower(old_times[1], times[1], max(rounding)),
    plan_old_runs, plan_new_runs, plan_new_times) AS plan_slower
FROM (
  SELECT
    user_name, database_name, query_id, plan_id,
    sumIf(runs, NOT recent) AS old_runs,
    sumIf(runs, recent) AS new_runs,
    quantilesExactWeightedStateIf(0.5, 0.95)(seconds, runs, NOT recent) AS old_state,
    quantilesExactWeightedStateIf(0.5, 0.95)(seconds, runs, recent) AS new_state,
    [sumIf(cpu, NOT recent), sumIf(spill, NOT recent), sumIf(disk_read, NOT recent), sumIf(tuples, NOT recent)] AS old_sums,
    [sumIf(cpu, recent), sumIf(spill, recent), sumIf(disk_read, recent), sumIf(tuples, recent)] AS new_sums,
    max(NOT averaged) AS rounding
  FROM (
    SELECT
      user_name, database_name, query_id, plan_id,
      collect_time >= ? AS recent,
      ifNull(stat_kind, '') = 'SK_AGGREGATED' AS averaged,
      if(averaged, toUInt64(greatest(ifNull(calls, 1), 1)), toUInt64(1)) AS runs,
      if(averaged, ifNull(mean_time, 0) / 1e9,
        toFloat64(greatest(dateDiff('second', ifNull(start_time, collect_time), ifNull(end_time, collect_time)), 0))) AS seconds,
      ` + cpuExpression + ` AS cpu,
      toFloat64(ifNull(total_spill_totalbytes, 0)) AS spill,
      toFloat64(ifNull(total_readbytes, 0)) AS disk_read,
      toFloat64(ifNull(total_tuplecount, 0)) AS tuples
    FROM %s
    WHERE ` + comparableRuns + `
  )
  GROUP BY user_name, database_name, query_id, plan_id
)
GROUP BY user_name, database_name, query_id
HAVING sum(old_runs) >= min_runs AND sum(new_runs) >= min_runs AND (all_slower OR has(plan_slower, 1))
ORDER BY (new_times[1] - old_times[1]) * sum(new_runs) DESC, user_name, database_name, query_id
LIMIT ?`

type regressionRow struct {
	UserName     string      `ch:"user_name"`
	DatabaseName string      `ch:"database_name"`
	QueryID      string      `ch:"query_id"`
	OldTimes     []float64   `ch:"old_times"`
	NewTimes     []float64   `ch:"new_times"`
	AllSlower    uint8       `ch:"all_slower"`
	PlanIDs      []string    `ch:"plan_ids"`
	PlanOldRuns  []uint64    `ch:"plan_old_runs"`
	PlanNewRuns  []uint64    `ch:"plan_new_runs"`
	PlanOldTimes [][]float64 `ch:"plan_old_times"`
	PlanNewTimes [][]float64 `ch:"plan_new_times"`
	PlanOldSums  [][]float64 `ch:"plan_old_sums"`
	PlanNewSums  [][]float64 `ch:"plan_new_sums"`
	PlanSlower   []uint8     `ch:"plan_slower"`
}

func (s *Service) findRegressions(ctx context.Context, cfg config.QueryRegressionsConfig, clusterID string, now time.Time) (*RegressionReport, error) {
	conn, table, err := s.connect(ctx)
	if err != nil {
		return nil, err
	}
	to := now.UTC().Truncate(time.Second)
	recentFrom := to.Add(-cfg.RecentWindow)
	report := &RegressionReport{
		BaselineFrom: recentFrom.Add(-cfg.BaselineWindow),
		RecentFrom:   recentFrom,
		To:           to,
		Queries:      []Regression{},
	}
	var rows []regressionRow
	if err := conn.Select(ctx, &rows, fmt.Sprintf(findRegressionsSQL, table)+regressionSettings,
		cfg.MinRuns, cfg.MinSlowdown.Seconds(), cfg.MinFactor, recentFrom,
		clusterID, report.BaselineFrom, to, maxRegressions+1); err != nil {
		return nil, fmt.Errorf("compare archived queries: %w", err)
	}
	if len(rows) > maxRegressions {
		rows, report.Truncated = rows[:maxRegressions], true
	}
	for _, row := range rows {
		report.Queries = append(report.Queries, row.regression())
	}
	if err := s.addQueryTexts(ctx, clusterID, report); err != nil {
		return nil, err
	}
	return report, nil
}

func (row regressionRow) regression() Regression {
	plans := make([]PlanStats, len(row.PlanIDs))
	slower := map[string]bool{}
	var old, recent windowSums
	for i, id := range row.PlanIDs {
		oldPlan := windowSums{runs: row.PlanOldRuns[i], sums: row.PlanOldSums[i]}
		newPlan := windowSums{runs: row.PlanNewRuns[i], sums: row.PlanNewSums[i]}
		old.add(oldPlan)
		recent.add(newPlan)
		plans[i] = PlanStats{PlanID: id, Baseline: oldPlan.stats(row.PlanOldTimes[i]), Recent: newPlan.stats(row.PlanNewTimes[i])}
		slower[id] = row.PlanSlower[i] != 0
	}
	byRuns := func(runs func(PlanStats) uint64) func(a, b PlanStats) int {
		return func(a, b PlanStats) int {
			return cmp.Or(cmp.Compare(runs(b), runs(a)), cmp.Compare(a.PlanID, b.PlanID))
		}
	}
	slices.SortFunc(plans, byRuns(func(p PlanStats) uint64 { return p.Baseline.Runs }))
	q := Regression{
		QueryID: row.QueryID, User: row.UserName, Database: row.DatabaseName,
		Baseline: old.stats(row.OldTimes), Recent: recent.stats(row.NewTimes),
		BaselinePlanID: plans[0].PlanID,
	}
	slices.SortFunc(plans, byRuns(func(p PlanStats) uint64 { return p.Recent.Runs }))
	current := plans[0]
	if row.AllSlower == 0 {
		q.NewPlanOnly = true
		current = plans[slices.IndexFunc(plans, func(p PlanStats) bool { return slower[p.PlanID] })]
		q.Recent = current.Recent
	}
	q.RecentPlanID = current.PlanID
	q.PlanChanged = q.BaselinePlanID != q.RecentPlanID
	// A mean of 0 is not archived for a run that took any time.
	q.Factor = q.Recent.MedianSeconds / max(q.Baseline.MedianSeconds, 0.001)

	// Keep the two plans that are compared, then those with the most runs.
	compared := func(p PlanStats) int {
		if p.PlanID == q.BaselinePlanID || p.PlanID == q.RecentPlanID {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(plans, func(a, b PlanStats) int { return cmp.Compare(compared(a), compared(b)) })
	q.Plans = plans[:min(len(plans), maxRegressionPlans)]
	return q
}

// windowSums has the runs of a window and their total CPU time, spilled bytes,
// bytes read from disk and result rows.
type windowSums struct {
	runs uint64
	sums []float64
}

func (w *windowSums) add(other windowSums) {
	if w.sums == nil {
		w.sums = make([]float64, len(other.sums))
	}
	w.runs += other.runs
	for i, value := range other.sums {
		w.sums[i] += value
	}
}

// stats needs the median and the 95th percentile of the run time.
func (w windowSums) stats(times []float64) WindowStats {
	if w.runs == 0 {
		return WindowStats{}
	}
	runs := float64(w.runs)
	return WindowStats{
		Runs: w.runs, MedianSeconds: times[0], P95Seconds: times[1],
		CPUSeconds: w.sums[0] / runs, SpillBytes: w.sums[1] / runs, DiskReadBytes: w.sums[2] / runs, Rows: w.sums[3] / runs,
	}
}

type queryTextRow struct {
	UserName     string `ch:"user_name"`
	DatabaseName string `ch:"database_name"`
	QueryID      string `ch:"query_id"`
	QueryText    string `ch:"text"`
}

// addQueryTexts reads the texts separately: the comparison covers many rows,
// and the text column is the widest one.
func (s *Service) addQueryTexts(ctx context.Context, clusterID string, report *RegressionReport) error {
	if len(report.Queries) == 0 {
		return nil
	}
	conn, table, err := s.connect(ctx)
	if err != nil {
		return err
	}
	args := []any{clusterID, report.RecentFrom, report.To}
	for _, q := range report.Queries {
		id, err := strconv.ParseUint(q.QueryID, 10, 64)
		if err != nil {
			return fmt.Errorf("query id %q: %w", q.QueryID, err)
		}
		args = append(args, q.User, q.Database, id)
	}
	keys := strings.TrimSuffix(strings.Repeat("(?, ?, ?), ", len(report.Queries)), ", ")
	var rows []queryTextRow
	if err := conn.Select(ctx, &rows, `SELECT user_name, database_name, toString(query_id) AS query_id,
    any(substringUTF8(ifNull(query_text, ''), 1, 1000)) AS text
  FROM `+table+` WHERE `+comparableRuns+` AND (user_name, database_name, query_id) IN (`+keys+`)
  GROUP BY user_name, database_name, query_id`+regressionSettings, args...); err != nil {
		return fmt.Errorf("read query texts: %w", err)
	}
	for i := range report.Queries {
		q := &report.Queries[i]
		for _, row := range rows {
			if row.UserName == q.User && row.DatabaseName == q.Database && row.QueryID == q.QueryID {
				q.QueryText = row.QueryText
			}
		}
	}
	return nil
}

type planRunRow struct {
	QuerySummary
	PlanText string `ch:"plan_text"`
}

// regressionRuns returns the newest runs of a query with one plan.
func (s *Service) regressionRuns(ctx context.Context, clusterID string, q Regression, planID string, from, to time.Time) (RegressionRuns, error) {
	result := RegressionRuns{Runs: []QuerySummary{}}
	conn, table, err := s.connect(ctx)
	if err != nil {
		return result, err
	}
	var rows []planRunRow
	if err := conn.Select(ctx, &rows, `SELECT `+summarySelectColumns+`, ifNull(plan_text, '') AS plan_text
  FROM `+table+` WHERE `+comparableRuns+`
    AND user_name = ? AND database_name = ? AND query_id = toUInt64(?) AND plan_id = toUInt64(?)
  ORDER BY collect_time DESC, sess_id DESC, ccnt DESC LIMIT ?`+regressionSettings,
		clusterID, from, to, q.User, q.Database, q.QueryID, planID, maxExampleRuns); err != nil {
		return result, fmt.Errorf("read runs of plan %s: %w", planID, err)
	}
	for _, row := range rows {
		result.Runs = append(result.Runs, row.QuerySummary)
		if result.PlanText == "" {
			result.PlanText = row.PlanText
		}
	}
	return result, nil
}
