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
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/apache/cloudberry-command-center/internal/config"
)

type RecommendationMeasurement struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

type Recommendation struct {
	ID           string                      `json:"id"`
	Kind         string                      `json:"kind"`
	Severity     string                      `json:"severity"`
	Score        float64                     `json:"score"`
	Database     string                      `json:"database"`
	Schema       string                      `json:"schema"`
	Table        string                      `json:"table"`
	OID          uint32                      `json:"oid"`
	Reason       string                      `json:"reason"`
	Measurements []RecommendationMeasurement `json:"measurements"`
	Suggestion   string                      `json:"suggestion"`
	Hint         string                      `json:"hint,omitempty"`
}

type RecommendationCounts struct {
	Vacuum  int `json:"vacuum"`
	Analyze int `json:"analyze"`
	Skew    int `json:"skew"`
}

type RecommendationSnapshot struct {
	GeneratedAt     time.Time                    `json:"generatedAt"`
	DurationMs      int64                        `json:"durationMs"`
	ScannedTables   int                          `json:"scannedTables"`
	Thresholds      config.RecommendationsConfig `json:"thresholds"`
	Counts          RecommendationCounts         `json:"counts"`
	Recommendations []Recommendation             `json:"recommendations"`
	// DatabaseErrors lists databases that were skipped because they could
	// not be read; recommendations for the other databases are still valid.
	DatabaseErrors []DatabaseError `json:"databaseErrors,omitempty"`
	// Warnings describes checks that were skipped, such as a failed skew
	// analysis.
	Warnings []string `json:"warnings,omitempty"`
}

type recTableStats struct {
	OID                  uint32     `db:"oid"`
	Schema               string     `db:"schema_name"`
	Table                string     `db:"table_name"`
	RelKind              string     `db:"rel_kind"`
	AccessMethod         string     `db:"access_method"`
	RelTuples            int64      `db:"rel_tuples"`
	LiveTuples           int64      `db:"live_tuples"`
	DeadTuples           int64      `db:"dead_tuples"`
	ModifiedSinceAnalyze int64      `db:"modified_since_analyze"`
	LastAnalyze          *time.Time `db:"last_analyze"`
	LastAutoanalyze      *time.Time `db:"last_autoanalyze"`
}

type recSizeRow struct {
	OID        uint32 `db:"oid"`
	TableBytes int64  `db:"table_bytes"`
	IndexBytes int64  `db:"index_bytes"`
}

type recBloatRow struct {
	OID           uint32  `db:"oid"`
	ActualPages   float64 `db:"actual_pages"`
	ExpectedPages float64 `db:"expected_pages"`
}

type recBloatDiagRow struct {
	OID       uint32 `db:"oid"`
	Diagnosis string `db:"diagnosis"`
}

type recAOHiddenRow struct {
	OID        uint32 `db:"oid"`
	HiddenRows int64  `db:"hidden_rows"`
	TotalRows  int64  `db:"total_rows"`
}

// recTableStatsQ reads dead tuples and changes since the last analyze from
// pg_stat_all_tables. On Cloudberry this view has only the coordinator's
// counters. Rows of distributed tables live on the segments, so n_dead_tup
// and n_mod_since_analyze are mostly zero here, and the VACUUM / ANALYZE
// checks rely on bloat and never-analyzed signals instead.
//
// Checked on Cloudberry 2.2.0: there is no gp_stat_all_tables_summary view,
// and gp_dist_random('pg_stat_all_tables') fails because the argument is a
// view. Switch to a cluster-wide source if a later release adds one.
const recTableStatsQ = `
SELECT c.oid AS oid,
       n.nspname AS schema_name,
       c.relname AS table_name,
       c.relkind::text AS rel_kind,
       COALESCE(a.amname, '') AS access_method,
       COALESCE(c.reltuples, 0)::bigint AS rel_tuples,
       COALESCE(st.n_live_tup, 0)::bigint AS live_tuples,
       COALESCE(st.n_dead_tup, 0)::bigint AS dead_tuples,
       COALESCE(st.n_mod_since_analyze, 0)::bigint AS modified_since_analyze,
       st.last_analyze,
       st.last_autoanalyze
FROM pg_class c
JOIN pg_namespace n ON n.oid = c.relnamespace
LEFT JOIN pg_am a ON a.oid = c.relam
LEFT JOIN pg_stat_all_tables st ON st.relid = c.oid
WHERE c.relkind IN ('r', 'p')
  AND n.nspname NOT LIKE 'pg_%'
  AND n.nspname NOT IN ('information_schema', 'gp_toolkit')`

const recSizesQ = `
SELECT sotaidoid AS oid,
       sotaidtablesize::bigint AS table_bytes,
       sotaididxsize::bigint AS index_bytes
FROM gp_toolkit.gp_size_of_table_and_indexes_disk`

const recBloatQ = `
SELECT btdrelid AS oid,
       COALESCE(btdrelpages, 0)::double precision AS actual_pages,
       COALESCE(btdexppages, 0)::double precision AS expected_pages
FROM gp_toolkit.gp_bloat_expected_pages`

const recBloatDiagQ = `
SELECT bdirelid AS oid, COALESCE(bdidiag, '') AS diagnosis
FROM gp_toolkit.gp_bloat_diag`

// recAOHiddenQ reads visibility-map counters for the $1 largest
// append-optimized tables only. Calling __gp_aovisimap_hidden_info for every
// AO table on every refresh was the slowest part of the snapshot.
const recAOHiddenQ = `
SELECT pa.relid AS oid,
       COALESCE(sum(h.hidden_tupcount), 0)::bigint AS hidden_rows,
       COALESCE(sum(h.total_tupcount), 0)::bigint AS total_rows
FROM (
  SELECT a.relid
  FROM pg_appendonly a
  JOIN gp_toolkit.gp_size_of_table_disk s ON s.sotdoid = a.relid
  ORDER BY s.sotdsize DESC
  LIMIT $1
) pa
JOIN LATERAL gp_toolkit.__gp_aovisimap_hidden_info(pa.relid::regclass) h ON true
GROUP BY pa.relid`

// GetRecommendations builds a read-only maintenance recommendation snapshot
// from catalog statistics. Callers are expected to cache the result.
func GetRecommendations(ctx context.Context, thresholds config.RecommendationsConfig) (*RecommendationSnapshot, error) {
	start := time.Now()
	snapshot := &RecommendationSnapshot{
		GeneratedAt:     start,
		Thresholds:      thresholds,
		Recommendations: make([]Recommendation, 0),
	}
	// Skew comes from the shared, bounded skew analysis that also feeds the
	// Storage page, so the expensive row counting runs once for both.
	skew := make(map[string]map[uint32]float64)
	if thresholds.SkewMinCoefficient > 0 && thresholds.SkewMaxTables > 0 {
		analysis, err := GetSkewAnalysis(ctx, thresholds.SkewMaxTables)
		if err != nil {
			snapshot.Warnings = append(snapshot.Warnings, fmt.Sprintf("skew analysis unavailable: %v", err))
		} else {
			skew = skewByDatabase(analysis)
		}
	}
	failures, err := forEachDatabase(ctx, func(ctx context.Context, database string, conn *Connection) error {
		return collectDatabaseRecommendations(ctx, conn, database, thresholds, skew[database], snapshot)
	}, skipFailedDatabases)
	if err != nil {
		return nil, fmt.Errorf("collect recommendations: %w", err)
	}
	snapshot.DatabaseErrors = failures
	sort.SliceStable(snapshot.Recommendations, func(i, j int) bool {
		left, right := snapshot.Recommendations[i], snapshot.Recommendations[j]
		if left.Score != right.Score {
			return left.Score > right.Score
		}
		if left.Kind != right.Kind {
			return left.Kind < right.Kind
		}
		if left.Database != right.Database {
			return left.Database < right.Database
		}
		if left.Schema != right.Schema {
			return left.Schema < right.Schema
		}
		return left.Table < right.Table
	})
	for _, item := range snapshot.Recommendations {
		switch item.Kind {
		case "VACUUM":
			snapshot.Counts.Vacuum++
		case "ANALYZE":
			snapshot.Counts.Analyze++
		case "SKEW":
			snapshot.Counts.Skew++
		}
	}
	snapshot.DurationMs = time.Since(start).Milliseconds()
	return snapshot, nil
}

func collectDatabaseRecommendations(ctx context.Context, conn *Connection, database string, thresholds config.RecommendationsConfig, skewByOID map[uint32]float64, snapshot *RecommendationSnapshot) error {
	stats := make([]recTableStats, 0)
	if err := queryOnDB(ctx, conn, recTableStatsQ, &stats); err != nil {
		return fmt.Errorf("query table statistics: %w", err)
	}
	sizes := make([]recSizeRow, 0)
	if err := queryOnDB(ctx, conn, recSizesQ, &sizes); err != nil {
		return fmt.Errorf("query table sizes: %w", err)
	}
	bloats := make([]recBloatRow, 0)
	if err := queryOnDB(ctx, conn, recBloatQ, &bloats); err != nil {
		return fmt.Errorf("query bloat estimates: %w", err)
	}
	diagnoses := make([]recBloatDiagRow, 0)
	if err := queryOnDB(ctx, conn, recBloatDiagQ, &diagnoses); err != nil {
		return fmt.Errorf("query bloat diagnostics: %w", err)
	}
	hiddenRows := make([]recAOHiddenRow, 0)
	if thresholds.VacuumAOInvisiblePercent > 0 && thresholds.AOHiddenMaxTables > 0 {
		if err := queryOnDB(ctx, conn, recAOHiddenQ, &hiddenRows, thresholds.AOHiddenMaxTables); err != nil {
			return fmt.Errorf("query AO hidden rows: %w", err)
		}
	}

	sizesByOID := make(map[uint32]recSizeRow, len(sizes))
	for _, row := range sizes {
		sizesByOID[row.OID] = row
	}
	bloatByOID := make(map[uint32]recBloatRow, len(bloats))
	for _, row := range bloats {
		bloatByOID[row.OID] = row
	}
	diagByOID := make(map[uint32]string, len(diagnoses))
	for _, row := range diagnoses {
		diagByOID[row.OID] = row.Diagnosis
	}
	hiddenByOID := make(map[uint32]recAOHiddenRow, len(hiddenRows))
	for _, row := range hiddenRows {
		hiddenByOID[row.OID] = row
	}

	snapshot.ScannedTables += len(stats)
	for _, table := range stats {
		// Partitioned roots do not hold storage themselves; their leaf tables
		// are covered individually by the stats query.
		if table.RelKind == "p" {
			continue
		}
		size := sizesByOID[table.OID]
		bloat := bloatByOID[table.OID]
		hidden := hiddenByOID[table.OID]
		coefficient := skewByOID[table.OID]
		recommendations := classifyRecommendations(database, table, size, bloat, diagByOID[table.OID], hidden, coefficient, thresholds)
		snapshot.Recommendations = append(snapshot.Recommendations, recommendations...)
	}
	return nil
}

func classifyRecommendations(database string, table recTableStats, size recSizeRow, bloat recBloatRow, diag string, hidden recAOHiddenRow, coefficient float64, thresholds config.RecommendationsConfig) []Recommendation {
	result := make([]Recommendation, 0, 3)
	rowEstimate := table.RelTuples
	if rowEstimate < 0 {
		rowEstimate = 0
	}
	liveRows := table.LiveTuples
	if liveRows < 0 {
		liveRows = 0
	}
	deadRatio := percent(table.DeadTuples, liveRows+table.DeadTuples)
	bloatRatio := 0.0
	if bloat.ExpectedPages > 0 && bloat.ActualPages > bloat.ExpectedPages {
		bloatRatio = (bloat.ActualPages - bloat.ExpectedPages) / bloat.ExpectedPages * 100
	}
	hiddenRatio := percent(hidden.HiddenRows, hidden.TotalRows)
	modifiedRatio := percent(table.ModifiedSinceAnalyze, rowEstimate)
	neverAnalyzed := table.LastAnalyze == nil && table.LastAutoanalyze == nil

	vacuumReasons := make([]string, 0, 3)
	vacuumScore := 0.0
	if thresholds.VacuumDeadTuplePercent > 0 &&
		table.DeadTuples >= thresholds.VacuumMinDeadTuples &&
		deadRatio >= thresholds.VacuumDeadTuplePercent {
		vacuumReasons = append(vacuumReasons, fmt.Sprintf("high dead tuple ratio (%.1f%%)", deadRatio))
		vacuumScore = maxFloat(vacuumScore, ratioScore(deadRatio, thresholds.VacuumDeadTuplePercent))
	}
	if thresholds.VacuumBloatPercent > 0 && bloatRatio >= thresholds.VacuumBloatPercent {
		vacuumReasons = append(vacuumReasons, fmt.Sprintf("estimated table bloat is %.1f%%", bloatRatio))
		vacuumScore = maxFloat(vacuumScore, ratioScore(bloatRatio, thresholds.VacuumBloatPercent))
	}
	if thresholds.VacuumAOInvisiblePercent > 0 &&
		hidden.TotalRows > 0 &&
		hiddenRatio >= thresholds.VacuumAOInvisiblePercent {
		vacuumReasons = append(vacuumReasons, fmt.Sprintf("AO table has %d hidden rows (%.1f%%)", hidden.HiddenRows, hiddenRatio))
		vacuumScore = maxFloat(vacuumScore, ratioScore(hiddenRatio, thresholds.VacuumAOInvisiblePercent))
	}
	if len(vacuumReasons) > 0 {
		measurements := []RecommendationMeasurement{
			{Label: "Dead tuples", Value: fmt.Sprintf("%d (%.1f%% of live + dead rows)", table.DeadTuples, deadRatio)},
		}
		if bloat.ExpectedPages > 0 {
			measurements = append(measurements, RecommendationMeasurement{
				Label: "Estimated bloat",
				Value: fmt.Sprintf("%.1f%% (%d actual / %d expected pages)", bloatRatio, int64(bloat.ActualPages), int64(bloat.ExpectedPages)),
			})
		}
		if hidden.TotalRows > 0 {
			measurements = append(measurements, RecommendationMeasurement{
				Label: "AO hidden rows",
				Value: fmt.Sprintf("%d / %d (%.1f%%)", hidden.HiddenRows, hidden.TotalRows, hiddenRatio),
			})
		}
		if diag != "" {
			measurements = append(measurements, RecommendationMeasurement{Label: "Bloat diagnosis", Value: diag})
		}
		result = append(result, Recommendation{
			ID:           recommendationID("VACUUM", database, table.Schema, table.Table),
			Kind:         "VACUUM",
			Severity:     recommendationSeverity(vacuumScore),
			Score:        vacuumScore,
			Database:     database,
			Schema:       table.Schema,
			Table:        table.Table,
			OID:          table.OID,
			Reason:       strings.Join(vacuumReasons, "; "),
			Measurements: measurements,
			Suggestion:   fmt.Sprintf("VACUUM %s.%s;", quoteSQLIdentifier(table.Schema), quoteSQLIdentifier(table.Table)),
			Hint:         "Run the statement during a maintenance window; the suggestion is not executed automatically.",
		})
	}

	analyzeReasons := make([]string, 0, 2)
	analyzeScore := 0.0
	if thresholds.AnalyzeNeverMinTableBytes > 0 &&
		neverAnalyzed &&
		size.TableBytes >= thresholds.AnalyzeNeverMinTableBytes {
		analyzeReasons = append(analyzeReasons, "table has never been analyzed")
		analyzeScore = maxFloat(analyzeScore, 120)
	}
	if thresholds.AnalyzeModifiedPercent > 0 &&
		table.ModifiedSinceAnalyze >= thresholds.AnalyzeMinModifiedRows &&
		modifiedRatio >= thresholds.AnalyzeModifiedPercent {
		analyzeReasons = append(analyzeReasons, fmt.Sprintf("%d rows changed since the last analyze (%.1f%%)", table.ModifiedSinceAnalyze, modifiedRatio))
		analyzeScore = maxFloat(analyzeScore, ratioScore(modifiedRatio, thresholds.AnalyzeModifiedPercent))
	}
	if len(analyzeReasons) > 0 {
		measurements := make([]RecommendationMeasurement, 0, 3)
		if !neverAnalyzed {
			measurements = append(measurements, RecommendationMeasurement{
				Label: "Rows changed since analyze",
				Value: fmt.Sprintf("%d (%.1f%% of estimated rows)", table.ModifiedSinceAnalyze, modifiedRatio),
			})
		}
		measurements = append(measurements, RecommendationMeasurement{
			Label: "Last analyze", Value: lastAnalyzeLabel(table),
		})
		if neverAnalyzed {
			measurements = append(measurements, RecommendationMeasurement{
				Label: "Table size", Value: formatRecommendationBytes(size.TableBytes),
			})
		}
		result = append(result, Recommendation{
			ID:           recommendationID("ANALYZE", database, table.Schema, table.Table),
			Kind:         "ANALYZE",
			Severity:     recommendationSeverity(analyzeScore),
			Score:        analyzeScore,
			Database:     database,
			Schema:       table.Schema,
			Table:        table.Table,
			OID:          table.OID,
			Reason:       strings.Join(analyzeReasons, "; "),
			Measurements: measurements,
			Suggestion:   fmt.Sprintf("ANALYZE %s.%s;", quoteSQLIdentifier(table.Schema), quoteSQLIdentifier(table.Table)),
			Hint:         "ANALYZE refreshes planner statistics without changing table data.",
		})
	}

	if thresholds.SkewMinCoefficient > 0 &&
		coefficient >= thresholds.SkewMinCoefficient &&
		rowEstimate >= thresholds.SkewMinRows {
		score := ratioScore(coefficient, thresholds.SkewMinCoefficient)
		result = append(result, Recommendation{
			ID:       recommendationID("SKEW", database, table.Schema, table.Table),
			Kind:     "SKEW",
			Severity: recommendationSeverity(score),
			Score:    score,
			Database: database,
			Schema:   table.Schema,
			Table:    table.Table,
			OID:      table.OID,
			Reason:   fmt.Sprintf("skew coefficient %.2f is above the threshold %.2f", coefficient, thresholds.SkewMinCoefficient),
			Measurements: []RecommendationMeasurement{
				{Label: "Skew coefficient", Value: fmt.Sprintf("%.2f", coefficient)},
				{Label: "Row estimate", Value: fmt.Sprintf("%d", rowEstimate)},
			},
			Suggestion: fmt.Sprintf("ALTER TABLE %s.%s SET DISTRIBUTED BY (<column>);", quoteSQLIdentifier(table.Schema), quoteSQLIdentifier(table.Table)),
			Hint:       "Pick a high-cardinality column used by joins that spreads rows evenly across segments; verify the new key before changing a large table.",
		})
	}
	return result
}

func percent(value, total int64) float64 {
	if total <= 0 || value <= 0 {
		return 0
	}
	return float64(value) / float64(total) * 100
}

func ratioScore(value, threshold float64) float64 {
	if threshold <= 0 {
		return 0
	}
	return value / threshold * 100
}

func maxFloat(left, right float64) float64 {
	if left > right {
		return left
	}
	return right
}

func recommendationSeverity(score float64) string {
	if score >= 200 {
		return "high"
	}
	return "medium"
}

func recommendationID(kind, database, schema, table string) string {
	return fmt.Sprintf("%s:%s.%s.%s", kind, database, schema, table)
}

func formatRecommendationBytes(value int64) string {
	if value < 1024 {
		return fmt.Sprintf("%d B", value)
	}
	units := []string{"KB", "MB", "GB", "TB"}
	size := float64(value) / 1024
	index := 0
	for size >= 1024 && index < len(units)-1 {
		size /= 1024
		index++
	}
	return fmt.Sprintf("%.2f %s", size, units[index])
}

func lastAnalyzeLabel(table recTableStats) string {
	if table.LastAnalyze != nil {
		return table.LastAnalyze.Format(time.RFC3339)
	}
	if table.LastAutoanalyze != nil {
		return table.LastAutoanalyze.Format(time.RFC3339)
	}
	return "never"
}
