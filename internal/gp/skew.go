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
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultSkewMaxTables is how many of the largest tables per database are
	// checked for data skew when no configuration is given.
	DefaultSkewMaxTables = 50

	// Counting rows per segment reads the whole table, so the skew analysis
	// is cached much longer than the cheap catalog snapshots and always runs
	// in the background.
	skewCacheTTL     = 30 * time.Minute
	skewLoadTimeout  = 15 * time.Minute
	storageSkewLimit = 20
)

// SkewAnalysis is the cluster-wide result of the bounded skew check.
type SkewAnalysis struct {
	CollectedAt    time.Time       `json:"collectedAt"`
	MaxTables      int             `json:"maxTables"`
	Tables         []StorageSkew   `json:"tables"`
	DatabaseErrors []DatabaseError `json:"databaseErrors,omitempty"`
}

// skewDetailsQ checks only the $1 largest user tables of the current
// database. gp_toolkit.gp_skew_coefficients would count the rows of every
// table on every request, and a LIMIT on top of it only applies after all of
// that work is done. Picking the candidates by on-disk size first reads
// file sizes only; gp_skew_details then counts rows for the short list.
const skewDetailsQ = `
SELECT t.oid,
       t.schema_name,
       t.table_name,
       d.segid AS segment_id,
       d.segtupcount::bigint AS row_count
FROM (
  SELECT c.oid AS oid, n.nspname AS schema_name, c.relname AS table_name
  FROM gp_toolkit.gp_size_of_table_disk s
  JOIN pg_class c ON c.oid = s.sotdoid
  JOIN pg_namespace n ON n.oid = c.relnamespace
  WHERE c.relkind = 'r'
    AND n.nspname NOT LIKE 'pg_%'
    AND n.nspname NOT IN ('information_schema', 'gp_toolkit')
  ORDER BY s.sotdsize DESC
  LIMIT $1
) t
JOIN LATERAL gp_toolkit.gp_skew_details(t.oid) d ON true
ORDER BY t.oid, d.segid`

var (
	skewCachesMu sync.Mutex
	skewCaches   = make(map[int]*SnapshotCache[*SkewAnalysis])
)

func skewCacheFor(maxTables int) *SnapshotCache[*SkewAnalysis] {
	skewCachesMu.Lock()
	defer skewCachesMu.Unlock()
	cache, ok := skewCaches[maxTables]
	if !ok {
		cache = NewSnapshotCache(skewCacheTTL, skewLoadTimeout, func(ctx context.Context) (*SkewAnalysis, error) {
			return collectSkewAnalysis(ctx, maxTables)
		})
		skewCaches[maxTables] = cache
	}
	return cache
}

// GetSkewAnalysis returns the cached skew analysis of the maxTables largest
// tables per database, waiting for the first run if there is none yet.
func GetSkewAnalysis(ctx context.Context, maxTables int) (*SkewAnalysis, error) {
	result, err := skewCacheFor(maxTables).Get(ctx, false)
	if err != nil {
		return nil, err
	}
	return result.Value, nil
}

// PeekSkewAnalysis returns the cached skew analysis without waiting and
// starts a background run when it is missing or old. ok is false while the
// first run is still going.
func PeekSkewAnalysis(maxTables int) (*SkewAnalysis, bool) {
	result, ok := skewCacheFor(maxTables).Peek()
	return result.Value, ok
}

func collectSkewAnalysis(ctx context.Context, maxTables int) (*SkewAnalysis, error) {
	analysis := &SkewAnalysis{
		CollectedAt: time.Now(),
		MaxTables:   maxTables,
		Tables:      make([]StorageSkew, 0),
	}
	failures, err := forEachDatabase(ctx, func(ctx context.Context, database string, conn *Connection) error {
		tables, err := collectDatabaseSkew(ctx, conn, database, maxTables)
		if err != nil {
			return err
		}
		analysis.Tables = append(analysis.Tables, tables...)
		return nil
	}, skipFailedDatabases)
	if err != nil {
		return nil, fmt.Errorf("collect skew analysis: %w", err)
	}
	analysis.DatabaseErrors = failures
	sortSkew(analysis.Tables)
	return analysis, nil
}

func collectDatabaseSkew(ctx context.Context, conn *Connection, database string, maxTables int) ([]StorageSkew, error) {
	rows := make([]storageSkewRow, 0)
	if err := queryOnDB(ctx, conn, skewDetailsQ, &rows, maxTables); err != nil {
		return nil, fmt.Errorf("query table skew: %w", err)
	}
	tables := buildSkewTables(database, rows)
	if len(tables) == 0 {
		return tables, nil
	}

	oids := make([]string, 0, len(tables))
	for _, table := range tables {
		oids = append(oids, strconv.FormatUint(uint64(table.OID), 10))
	}
	sizeQ := fmt.Sprintf(`
SELECT c.oid AS oid, c.gp_segment_id AS segment_id,
       pg_total_relation_size(c.oid)::bigint AS size_bytes
FROM gp_dist_random('pg_class') c
WHERE c.oid IN (%s)
ORDER BY c.oid, c.gp_segment_id`, strings.Join(oids, ","))
	sizes := make([]storageSegmentSizeRow, 0)
	if err := queryOnDB(ctx, conn, sizeQ, &sizes); err != nil {
		return nil, fmt.Errorf("query per-segment table sizes: %w", err)
	}
	mergeSkewSegmentSizes(tables, sizes)
	return tables, nil
}

// buildSkewTables groups per-segment row counts by table and computes the
// skew coefficient the same way gp_toolkit.gp_skew_coefficient does:
// stddev(row count) / avg(row count) * 100.
func buildSkewTables(database string, rows []storageSkewRow) []StorageSkew {
	byOID := make(map[uint32]*StorageSkew)
	ordered := make([]*StorageSkew, 0)
	for _, row := range rows {
		item, ok := byOID[row.OID]
		if !ok {
			item = &StorageSkew{
				Database: database,
				Schema:   row.Schema,
				Table:    row.Table,
				OID:      row.OID,
				Segments: make([]StorageSkewSegment, 0),
			}
			byOID[row.OID] = item
			ordered = append(ordered, item)
		}
		item.Segments = append(item.Segments, StorageSkewSegment{SegmentID: row.SegmentID, RowCount: row.RowCount})
	}
	result := make([]StorageSkew, 0, len(ordered))
	for _, item := range ordered {
		counts := make([]int64, 0, len(item.Segments))
		for _, segment := range item.Segments {
			counts = append(counts, segment.RowCount)
		}
		item.Coefficient = skewCoefficient(counts)
		result = append(result, *item)
	}
	sortSkew(result)
	return result
}

// skewCoefficient returns the coefficient of variation in percent, using the
// sample standard deviation like PostgreSQL's stddev().
func skewCoefficient(counts []int64) float64 {
	if len(counts) < 2 {
		return 0
	}
	sum := 0.0
	for _, count := range counts {
		sum += float64(count)
	}
	mean := sum / float64(len(counts))
	if mean <= 0 {
		return 0
	}
	squares := 0.0
	for _, count := range counts {
		diff := float64(count) - mean
		squares += diff * diff
	}
	stddev := math.Sqrt(squares / float64(len(counts)-1))
	return stddev / mean * 100
}

func mergeSkewSegmentSizes(tables []StorageSkew, sizes []storageSegmentSizeRow) {
	byOID := make(map[uint32]map[int]int64)
	for _, row := range sizes {
		if byOID[row.OID] == nil {
			byOID[row.OID] = make(map[int]int64)
		}
		byOID[row.OID][row.SegmentID] = row.SizeBytes
	}
	for i := range tables {
		for j := range tables[i].Segments {
			tables[i].Segments[j].SizeBytes = byOID[tables[i].OID][tables[i].Segments[j].SegmentID]
		}
	}
}

func sortSkew(tables []StorageSkew) {
	sort.SliceStable(tables, func(i, j int) bool {
		if tables[i].Coefficient != tables[j].Coefficient {
			return tables[i].Coefficient > tables[j].Coefficient
		}
		if tables[i].Database != tables[j].Database {
			return tables[i].Database < tables[j].Database
		}
		return tables[i].OID < tables[j].OID
	})
}

// topSkewPerDatabase keeps the limit worst tables of each database, in the
// order of the input.
func topSkewPerDatabase(tables []StorageSkew, limit int) []StorageSkew {
	result := make([]StorageSkew, 0, len(tables))
	counts := make(map[string]int)
	for _, table := range tables {
		if counts[table.Database] >= limit {
			continue
		}
		counts[table.Database]++
		result = append(result, table)
	}
	return result
}

// skewByDatabase indexes skew coefficients by database and table OID.
func skewByDatabase(analysis *SkewAnalysis) map[string]map[uint32]float64 {
	result := make(map[string]map[uint32]float64)
	if analysis == nil {
		return result
	}
	for _, table := range analysis.Tables {
		if result[table.Database] == nil {
			result[table.Database] = make(map[uint32]float64)
		}
		result[table.Database][table.OID] = table.Coefficient
	}
	return result
}
