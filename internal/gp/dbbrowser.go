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
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ErrTableNotFound is returned when the requested database/schema/table
// combination is not a user table visible to the coordinator connection.
var ErrTableNotFound = errors.New("table not found")

type DatabaseTree struct {
	Databases   []DatabaseObject `json:"databases"`
	CollectedAt time.Time        `json:"collectedAt"`
	// DatabaseErrors lists databases whose objects could not be read. Those
	// databases are still listed, with an empty schema list and Error set.
	DatabaseErrors []DatabaseError `json:"databaseErrors,omitempty"`
	FromCache      bool            `json:"fromCache"`
	Stale          bool            `json:"stale"`
}

type DatabaseObject struct {
	Name    string         `json:"name"`
	Schemas []SchemaObject `json:"schemas"`
	Error   string         `json:"error,omitempty"`
}

type SchemaObject struct {
	Name   string        `json:"name"`
	Tables []TableObject `json:"tables"`
}

// TableObject is one table in the tree. Partitions are collapsed under
// their root table: the tree lists the root with PartitionCount (leaf
// partitions) and the table detail endpoint lists the partitions.
type TableObject struct {
	Name           string `json:"name" db:"table_name"`
	OID            uint32 `json:"oid" db:"oid"`
	RelKind        string `json:"relKind" db:"rel_kind"`
	IsPartition    bool   `json:"isPartition" db:"is_partition"`
	PartitionCount int64  `json:"partitionCount,omitempty" db:"partition_count"`
}

type TableColumn struct {
	Position    int    `json:"position" db:"position"`
	Name        string `json:"name" db:"name"`
	DataType    string `json:"dataType" db:"data_type"`
	NotNull     bool   `json:"notNull" db:"not_null"`
	DefaultExpr string `json:"defaultExpr" db:"default_expr"`
}

type TableSegment struct {
	SegmentID int    `json:"segmentId"`
	Hostname  string `json:"hostname"`
	RowCount  int64  `json:"rowCount"`
	SizeBytes int64  `json:"sizeBytes"`
}

type TableIndex struct {
	OID           uint32 `json:"oid"`
	Name          string `json:"name"`
	IsUnique      bool   `json:"isUnique"`
	IsPrimary     bool   `json:"isPrimary"`
	IsValid       bool   `json:"isValid"`
	Definition    string `json:"definition"`
	SizeBytes     int64  `json:"sizeBytes"`
	ScanCount     int64  `json:"scanCount"`
	TuplesRead    int64  `json:"tuplesRead"`
	TuplesFetched int64  `json:"tuplesFetched"`
}

type TablePartition struct {
	OID    uint32 `json:"oid"`
	Name   string `json:"name"`
	Level  int    `json:"level"`
	IsLeaf bool   `json:"isLeaf"`
	Bound  string `json:"bound"`
}

type TableDetail struct {
	Database           string           `json:"database"`
	Schema             string           `json:"schema"`
	Name               string           `json:"name"`
	OID                uint32           `json:"oid"`
	Owner              string           `json:"owner"`
	RelKind            string           `json:"relKind"`
	IsPartition        bool             `json:"isPartition"`
	RelTuples          int64            `json:"relTuples"`
	RelPages           int64            `json:"relPages"`
	Distribution       string           `json:"distribution"`
	PartitionKey       string           `json:"partitionKey"`
	PartitionBound     string           `json:"partitionBound"`
	AccessMethod       string           `json:"accessMethod"`
	StorageType        string           `json:"storageType"`
	Compression        string           `json:"compression"`
	Columns            []TableColumn    `json:"columns"`
	DDL                string           `json:"ddl"`
	TableBytes         int64            `json:"tableBytes"`
	IndexBytes         int64            `json:"indexBytes"`
	DataBytes          int64            `json:"dataBytes"`
	ToastBytes         int64            `json:"toastBytes"`
	AdditionalBytes    int64            `json:"additionalBytes"`
	TotalBytes         int64            `json:"totalBytes"`
	RowEstimate        int64            `json:"rowEstimate"`
	DeadTuples         int64            `json:"deadTuples"`
	LastVacuum         *time.Time       `json:"lastVacuum"`
	LastAutovacuum     *time.Time       `json:"lastAutovacuum"`
	LastAnalyze        *time.Time       `json:"lastAnalyze"`
	LastAutoanalyze    *time.Time       `json:"lastAutoanalyze"`
	BloatActualPages   int64            `json:"bloatActualPages"`
	BloatExpectedPages int64            `json:"bloatExpectedPages"`
	BloatRatioPercent  float64          `json:"bloatRatioPercent"`
	BloatBytes         int64            `json:"bloatBytes"`
	BloatDiagnosis     string           `json:"bloatDiagnosis"`
	Segments           []TableSegment   `json:"segments"`
	Indexes            []TableIndex     `json:"indexes"`
	Partitions         []TablePartition `json:"partitions"`
}

type dbTreeTableRow struct {
	SchemaName     string `db:"schema_name"`
	TableName      string `db:"table_name"`
	OID            uint32 `db:"oid"`
	RelKind        string `db:"rel_kind"`
	IsPartition    bool   `db:"is_partition"`
	PartitionCount int64  `db:"partition_count"`
}

type dbTableBaseRow struct {
	OID            uint32 `db:"oid"`
	RelKind        string `db:"rel_kind"`
	RelTuples      int64  `db:"rel_tuples"`
	RelPages       int64  `db:"rel_pages"`
	IsPartition    bool   `db:"is_partition"`
	Owner          string `db:"owner"`
	AccessMethod   string `db:"access_method"`
	Distribution   string `db:"distribution"`
	PartitionKey   string `db:"partition_key"`
	PartitionBound string `db:"partition_bound"`
}

type dbTableSizeRow struct {
	TableBytes      int64 `db:"table_bytes"`
	IndexBytes      int64 `db:"index_bytes"`
	DataBytes       int64 `db:"data_bytes"`
	ToastBytes      int64 `db:"toast_bytes"`
	AdditionalBytes int64 `db:"additional_bytes"`
}

type dbAOStorageRow struct {
	CompressionType  string `db:"compression_type"`
	CompressionLevel int    `db:"compression_level"`
	BlockSize        int    `db:"block_size"`
	ColumnStore      bool   `db:"column_store"`
}

type dbTableStatsRow struct {
	RelTuples       int64      `db:"rel_tuples"`
	LiveTuples      int64      `db:"live_tuples"`
	DeadTuples      int64      `db:"dead_tuples"`
	LastVacuum      *time.Time `db:"last_vacuum"`
	LastAutovacuum  *time.Time `db:"last_autovacuum"`
	LastAnalyze     *time.Time `db:"last_analyze"`
	LastAutoanalyze *time.Time `db:"last_autoanalyze"`
}

type dbBloatRow struct {
	ActualPages   float64 `db:"actual_pages"`
	ExpectedPages float64 `db:"expected_pages"`
	Diagnosis     string  `db:"diagnosis"`
	BlockSize     int     `db:"block_size"`
}

type dbIndexBaseRow struct {
	OID        uint32 `db:"oid"`
	Name       string `db:"name"`
	IsUnique   bool   `db:"is_unique"`
	IsPrimary  bool   `db:"is_primary"`
	IsValid    bool   `db:"is_valid"`
	Definition string `db:"definition"`
	SizeBytes  int64  `db:"size_bytes"`
}

type dbIndexStatRow struct {
	OID           uint32 `db:"oid"`
	ScanCount     int64  `db:"scan_count"`
	TuplesRead    int64  `db:"tuples_read"`
	TuplesFetched int64  `db:"tuples_fetched"`
}

type dbSegmentRow struct {
	SegmentID int   `db:"segment_id"`
	RowCount  int64 `db:"row_count"`
}

type dbSegmentSizeRow struct {
	SegmentID int   `db:"segment_id"`
	SizeBytes int64 `db:"size_bytes"`
}

type dbHostRow struct {
	SegmentID int    `db:"segment_id"`
	Hostname  string `db:"hostname"`
}

type dbPartitionRow struct {
	OID    uint32 `db:"oid"`
	Name   string `db:"name"`
	Level  int    `db:"level"`
	IsLeaf bool   `db:"is_leaf"`
	Bound  string `db:"bound"`
}

// dbTreeTablesQ lists top-level tables only. A partitioned table can have
// thousands of leaf partitions, so they are counted instead of listed.
const dbTreeTablesQ = `
SELECT n.nspname AS schema_name,
       c.relname AS table_name,
       c.oid AS oid,
       c.relkind::text AS rel_kind,
       c.relispartition AS is_partition,
       CASE WHEN c.relkind = 'p'
            THEN (SELECT count(*) FROM pg_partition_tree(c.oid) pt WHERE pt.isleaf)
            ELSE 0
       END::bigint AS partition_count
FROM pg_class c
JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE c.relkind IN ('r', 'p')
  AND NOT c.relispartition
  AND n.nspname NOT LIKE 'pg_%'
  AND n.nspname NOT IN ('information_schema', 'gp_toolkit')
ORDER BY n.nspname, c.relname`

const dbTableBaseQ = `
SELECT c.oid AS oid,
       c.relkind::text AS rel_kind,
       COALESCE(c.reltuples, 0)::bigint AS rel_tuples,
       COALESCE(c.relpages, 0)::bigint AS rel_pages,
       c.relispartition AS is_partition,
       pg_get_userbyid(c.relowner) AS owner,
       COALESCE(a.amname, '') AS access_method,
       COALESCE(pg_get_table_distributedby(c.oid), '') AS distribution,
       COALESCE(pg_get_partkeydef(c.oid), '') AS partition_key,
       COALESCE(pg_get_expr(c.relpartbound, c.oid), '') AS partition_bound
FROM pg_class c
JOIN pg_namespace n ON n.oid = c.relnamespace
LEFT JOIN pg_am a ON a.oid = c.relam
WHERE n.nspname = $1 AND c.relname = $2
  AND c.relkind IN ('r', 'p')`

const dbTableColumnsQ = `
SELECT a.attnum AS position,
       a.attname AS name,
       format_type(a.atttypid, a.atttypmod) AS data_type,
       a.attnotnull AS not_null,
       COALESCE(pg_get_expr(d.adbin, d.adrelid), '') AS default_expr
FROM pg_attribute a
LEFT JOIN pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
WHERE a.attrelid = $1::oid
  AND a.attnum > 0
  AND NOT a.attisdropped
ORDER BY a.attnum`

const dbTableSizesQ = `
SELECT s.sotaidtablesize::bigint AS table_bytes,
       s.sotaididxsize::bigint AS index_bytes,
       COALESCE(t.sotdsize, 0)::bigint AS data_bytes,
       COALESCE(t.sotdtoastsize, 0)::bigint AS toast_bytes,
       COALESCE(t.sotdadditionalsize, 0)::bigint AS additional_bytes
FROM gp_toolkit.gp_size_of_table_and_indexes_disk s
LEFT JOIN gp_toolkit.gp_size_of_table_disk t ON t.sotdoid = s.sotaidoid
WHERE s.sotaidoid = $1::oid`

const dbTableAOStorageQ = `
SELECT COALESCE(compresstype, '') AS compression_type,
       COALESCE(compresslevel, 0)::int AS compression_level,
       COALESCE(blocksize, 0)::int AS block_size,
       COALESCE(columnstore, false) AS column_store
FROM pg_appendonly
WHERE relid = $1::oid`

const dbTableStatsQ = `
SELECT COALESCE(c.reltuples, 0)::bigint AS rel_tuples,
       COALESCE(s.n_live_tup, 0)::bigint AS live_tuples,
       COALESCE(s.n_dead_tup, 0)::bigint AS dead_tuples,
       s.last_vacuum,
       s.last_autovacuum,
       s.last_analyze,
       s.last_autoanalyze
FROM pg_class c
LEFT JOIN pg_stat_all_tables s ON s.relid = c.oid
WHERE c.oid = $1::oid`

const dbTableBloatQ = `
SELECT COALESCE(b.btdrelpages, 0)::double precision AS actual_pages,
       COALESCE(b.btdexppages, 0)::double precision AS expected_pages,
       COALESCE(d.bdidiag, '') AS diagnosis,
       current_setting('block_size')::int AS block_size
FROM (SELECT $1::oid AS oid) x
LEFT JOIN gp_toolkit.gp_bloat_expected_pages b ON b.btdrelid = x.oid
LEFT JOIN gp_toolkit.gp_bloat_diag d ON d.bdirelid = x.oid`

const dbTableIndexesQ = `
SELECT i.indexrelid AS oid,
       c.relname AS name,
       i.indisunique AS is_unique,
       i.indisprimary AS is_primary,
       i.indisvalid AS is_valid,
       pg_get_indexdef(i.indexrelid) AS definition,
       pg_relation_size(i.indexrelid)::bigint AS size_bytes
FROM pg_index i
JOIN pg_class c ON c.oid = i.indexrelid
WHERE i.indrelid = $1::oid
ORDER BY c.relname`

const dbTableIndexStatsQ = `
SELECT indexrelid AS oid,
       COALESCE(idx_scan, 0)::bigint AS scan_count,
       COALESCE(idx_tup_read, 0)::bigint AS tuples_read,
       COALESCE(idx_tup_fetch, 0)::bigint AS tuples_fetched
FROM pg_stat_user_indexes
WHERE relid = $1::oid`

const dbTableSegmentsQ = `
SELECT segid AS segment_id, segtupcount::bigint AS row_count
FROM gp_toolkit.gp_skew_details($1::oid)
ORDER BY segid`

const dbTableSegmentSizesQ = `
SELECT c.gp_segment_id AS segment_id,
       pg_total_relation_size(c.oid)::bigint AS size_bytes
FROM gp_dist_random('pg_class') c
WHERE c.oid = $1::oid
ORDER BY c.gp_segment_id`

const dbSegmentHostsQ = `
SELECT content AS segment_id, hostname
FROM gp_segment_configuration
WHERE role = 'p' AND content >= 0
ORDER BY content`

const dbTablePartitionsQ = `
SELECT c.oid AS oid,
       c.relname AS name,
       pt.level AS level,
       pt.isleaf AS is_leaf,
       COALESCE(pg_get_expr(c.relpartbound, c.oid), '') AS bound
FROM pg_partition_tree($1::oid::regclass) pt
JOIN pg_class c ON c.oid = pt.relid
WHERE pt.level > 0
ORDER BY pt.level, c.relname`

func databaseAllowed(ctx context.Context, currentDB *Connection, database string) (bool, error) {
	names, err := databaseNames(ctx, currentDB)
	if err != nil {
		return false, err
	}
	for _, name := range names {
		if name == database {
			return true, nil
		}
	}
	return false, nil
}

const (
	databaseTreeTTL         = time.Minute
	databaseTreeLoadTimeout = 2 * time.Minute
)

var databaseTreeCache = NewSnapshotCache(databaseTreeTTL, databaseTreeLoadTimeout, collectDatabaseTree)

// GetDatabaseTree lists user databases, their schemas and tables. The tree
// is cached for a minute and shared by concurrent requests; refresh reloads
// it now.
func GetDatabaseTree(ctx context.Context, refresh bool) (*DatabaseTree, error) {
	cached, err := databaseTreeCache.Get(ctx, refresh)
	if err != nil {
		return nil, err
	}
	tree := *cached.Value
	tree.FromCache = cached.FromCache
	tree.Stale = cached.Stale
	return &tree, nil
}

// collectDatabaseTree reads the tree from every user database. System
// schemas (pg_*, information_schema, gp_toolkit) are hidden. A database that
// cannot be read is kept in the list with its error instead of failing the
// whole tree.
func collectDatabaseTree(ctx context.Context) (*DatabaseTree, error) {
	currentDB, err := currentGPConnection()
	if err != nil {
		return nil, err
	}
	names, err := databaseNames(ctx, currentDB)
	if err != nil {
		return nil, err
	}

	result := &DatabaseTree{
		Databases:   make([]DatabaseObject, 0, len(names)),
		CollectedAt: time.Now(),
	}
	byName := make(map[string]DatabaseObject, len(names))
	failures, err := forEachNamedDatabase(ctx, currentDB, names, func(ctx context.Context, name string, conn *Connection) error {
		rows := make([]dbTreeTableRow, 0)
		if queryErr := queryOnDB(ctx, conn, dbTreeTablesQ, &rows); queryErr != nil {
			return fmt.Errorf("query objects in database %s: %w", name, queryErr)
		}
		byName[name] = buildDatabaseObject(name, rows)
		return nil
	}, skipFailedDatabases)
	if err != nil {
		return nil, err
	}
	errorsByName := make(map[string]string, len(failures))
	for _, failure := range failures {
		errorsByName[failure.Database] = failure.Error
	}
	for _, name := range names {
		if object, ok := byName[name]; ok {
			result.Databases = append(result.Databases, object)
			continue
		}
		result.Databases = append(result.Databases, DatabaseObject{
			Name: name, Schemas: make([]SchemaObject, 0), Error: errorsByName[name],
		})
	}
	result.DatabaseErrors = failures
	return result, nil
}

func buildDatabaseObject(name string, rows []dbTreeTableRow) DatabaseObject {
	schemas := make(map[string]*SchemaObject)
	orderedSchemas := make([]string, 0)
	for _, row := range rows {
		schema, ok := schemas[row.SchemaName]
		if !ok {
			schema = &SchemaObject{Name: row.SchemaName, Tables: make([]TableObject, 0)}
			schemas[row.SchemaName] = schema
			orderedSchemas = append(orderedSchemas, row.SchemaName)
		}
		schema.Tables = append(schema.Tables, TableObject{
			Name:           row.TableName,
			OID:            row.OID,
			RelKind:        row.RelKind,
			IsPartition:    row.IsPartition,
			PartitionCount: row.PartitionCount,
		})
	}
	sort.Strings(orderedSchemas)
	dbObject := DatabaseObject{Name: name, Schemas: make([]SchemaObject, 0, len(orderedSchemas))}
	for _, schemaName := range orderedSchemas {
		dbObject.Schemas = append(dbObject.Schemas, *schemas[schemaName])
	}
	return dbObject
}

// GetTableDetail returns the full Details view for a user table. database is
// validated against the allowed database list before connecting.
func GetTableDetail(ctx context.Context, database, schema, table string) (*TableDetail, error) {
	currentDB, err := currentGPConnection()
	if err != nil {
		return nil, err
	}
	allowed, err := databaseAllowed(ctx, currentDB, database)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, ErrTableNotFound
	}
	conn, err := connectToDatabase(ctx, currentDB.log, currentDB.config, database)
	if err != nil {
		return nil, fmt.Errorf("connect to database %s for table detail: %w", database, err)
	}
	defer conn.closeTemporary()

	baseRows := make([]dbTableBaseRow, 0)
	if err := queryOnDB(ctx, conn, dbTableBaseQ, &baseRows, schema, table); err != nil {
		return nil, fmt.Errorf("query table metadata: %w", err)
	}
	if len(baseRows) == 0 {
		return nil, ErrTableNotFound
	}
	base := baseRows[0]
	oidArg := strconv.FormatUint(uint64(base.OID), 10)

	detail := &TableDetail{
		Database:       database,
		Schema:         schema,
		Name:           table,
		OID:            base.OID,
		Owner:          base.Owner,
		RelKind:        base.RelKind,
		IsPartition:    base.IsPartition,
		RelTuples:      base.RelTuples,
		RelPages:       base.RelPages,
		Distribution:   base.Distribution,
		PartitionKey:   base.PartitionKey,
		PartitionBound: base.PartitionBound,
		AccessMethod:   base.AccessMethod,
		Columns:        make([]TableColumn, 0),
		Segments:       make([]TableSegment, 0),
		Indexes:        make([]TableIndex, 0),
		Partitions:     make([]TablePartition, 0),
	}

	if err := queryOnDB(ctx, conn, dbTableColumnsQ, &detail.Columns, oidArg); err != nil {
		return nil, fmt.Errorf("query table columns: %w", err)
	}

	aoRows := make([]dbAOStorageRow, 0)
	if err := queryOnDB(ctx, conn, dbTableAOStorageQ, &aoRows, oidArg); err != nil {
		return nil, fmt.Errorf("query append-only storage metadata: %w", err)
	}
	if len(aoRows) > 0 {
		ao := aoRows[0]
		if ao.ColumnStore {
			detail.StorageType = "AO column"
		} else {
			detail.StorageType = "AO row"
		}
		detail.Compression = formatCompression(ao.CompressionType, ao.CompressionLevel)
	} else {
		detail.StorageType = describeAccessMethod(base.AccessMethod, base.RelKind)
	}

	sizeRows := make([]dbTableSizeRow, 0)
	if err := queryOnDB(ctx, conn, dbTableSizesQ, &sizeRows, oidArg); err != nil {
		return nil, fmt.Errorf("query table size: %w", err)
	}
	if len(sizeRows) > 0 {
		detail.TableBytes = sizeRows[0].TableBytes
		detail.IndexBytes = sizeRows[0].IndexBytes
		detail.DataBytes = sizeRows[0].DataBytes
		detail.ToastBytes = sizeRows[0].ToastBytes
		detail.AdditionalBytes = sizeRows[0].AdditionalBytes
	}
	detail.TotalBytes = detail.TableBytes + detail.IndexBytes

	statsRows := make([]dbTableStatsRow, 0)
	if err := queryOnDB(ctx, conn, dbTableStatsQ, &statsRows, oidArg); err != nil {
		return nil, fmt.Errorf("query table statistics: %w", err)
	}
	if len(statsRows) > 0 {
		stats := statsRows[0]
		detail.DeadTuples = stats.DeadTuples
		detail.LastVacuum = stats.LastVacuum
		detail.LastAutovacuum = stats.LastAutovacuum
		detail.LastAnalyze = stats.LastAnalyze
		detail.LastAutoanalyze = stats.LastAutoanalyze
		if stats.RelTuples > 0 {
			detail.RowEstimate = stats.RelTuples
		} else if stats.LiveTuples > 0 {
			detail.RowEstimate = stats.LiveTuples
		}
	}

	bloatRows := make([]dbBloatRow, 0)
	if err := queryOnDB(ctx, conn, dbTableBloatQ, &bloatRows, oidArg); err != nil {
		return nil, fmt.Errorf("query table bloat estimate: %w", err)
	}
	if base.RelPages > 0 {
		detail.BloatActualPages = base.RelPages
	}
	if len(bloatRows) > 0 {
		bloat := bloatRows[0]
		detail.BloatDiagnosis = bloat.Diagnosis
		if bloat.ExpectedPages > 0 {
			detail.BloatActualPages = int64(bloat.ActualPages)
			detail.BloatExpectedPages = int64(bloat.ExpectedPages)
			if bloat.ActualPages > bloat.ExpectedPages {
				detail.BloatRatioPercent = (bloat.ActualPages - bloat.ExpectedPages) / bloat.ExpectedPages * 100
				detail.BloatBytes = int64((bloat.ActualPages - bloat.ExpectedPages) * float64(bloat.BlockSize))
			}
		}
	}

	indexes := make([]dbIndexBaseRow, 0)
	if err := queryOnDB(ctx, conn, dbTableIndexesQ, &indexes, oidArg); err != nil {
		return nil, fmt.Errorf("query table indexes: %w", err)
	}
	indexStats := make([]dbIndexStatRow, 0)
	if err := queryOnDB(ctx, conn, dbTableIndexStatsQ, &indexStats, oidArg); err != nil {
		return nil, fmt.Errorf("query index usage: %w", err)
	}
	statsByOID := make(map[uint32]dbIndexStatRow, len(indexStats))
	for _, stat := range indexStats {
		statsByOID[stat.OID] = stat
	}
	for _, index := range indexes {
		stat := statsByOID[index.OID]
		detail.Indexes = append(detail.Indexes, TableIndex{
			OID:           index.OID,
			Name:          index.Name,
			IsUnique:      index.IsUnique,
			IsPrimary:     index.IsPrimary,
			IsValid:       index.IsValid,
			Definition:    index.Definition,
			SizeBytes:     index.SizeBytes,
			ScanCount:     stat.ScanCount,
			TuplesRead:    stat.TuplesRead,
			TuplesFetched: stat.TuplesFetched,
		})
	}

	if err := fillTableSegments(ctx, conn, detail, oidArg); err != nil {
		return nil, err
	}
	if detail.RowEstimate == 0 {
		for _, segment := range detail.Segments {
			detail.RowEstimate += segment.RowCount
		}
	}
	if err := fillTablePartitions(ctx, conn, detail, oidArg); err != nil {
		return nil, err
	}
	detail.DDL = buildTableDDL(detail)
	return detail, nil
}

func fillTableSegments(ctx context.Context, conn *Connection, detail *TableDetail, oidArg string) error {
	rows := make([]dbSegmentRow, 0)
	if err := queryOnDB(ctx, conn, dbTableSegmentsQ, &rows, oidArg); err != nil {
		return fmt.Errorf("query per-segment row counts: %w", err)
	}
	sizes := make([]dbSegmentSizeRow, 0)
	if err := queryOnDB(ctx, conn, dbTableSegmentSizesQ, &sizes, oidArg); err != nil {
		return fmt.Errorf("query per-segment table sizes: %w", err)
	}
	hosts := make([]dbHostRow, 0)
	if err := queryOnDB(ctx, conn, dbSegmentHostsQ, &hosts); err != nil {
		return fmt.Errorf("query segment host names: %w", err)
	}
	hostBySegment := make(map[int]string, len(hosts))
	for _, host := range hosts {
		hostBySegment[host.SegmentID] = host.Hostname
	}

	bySegment := make(map[int]*TableSegment)
	for _, row := range rows {
		segment := &TableSegment{SegmentID: row.SegmentID, Hostname: hostBySegment[row.SegmentID], RowCount: row.RowCount}
		bySegment[row.SegmentID] = segment
	}
	for _, row := range sizes {
		segment, ok := bySegment[row.SegmentID]
		if !ok {
			segment = &TableSegment{SegmentID: row.SegmentID, Hostname: hostBySegment[row.SegmentID]}
			bySegment[row.SegmentID] = segment
		}
		segment.SizeBytes = row.SizeBytes
	}
	segmentIDs := make([]int, 0, len(bySegment))
	for id := range bySegment {
		segmentIDs = append(segmentIDs, id)
	}
	sort.Ints(segmentIDs)
	for _, id := range segmentIDs {
		detail.Segments = append(detail.Segments, *bySegment[id])
	}
	return nil
}

func fillTablePartitions(ctx context.Context, conn *Connection, detail *TableDetail, oidArg string) error {
	if detail.RelKind != "p" {
		return nil
	}
	rows := make([]dbPartitionRow, 0)
	if err := queryOnDB(ctx, conn, dbTablePartitionsQ, &rows, oidArg); err != nil {
		return fmt.Errorf("query table partitions: %w", err)
	}
	for _, row := range rows {
		detail.Partitions = append(detail.Partitions, TablePartition(row))
	}
	return nil
}

func describeAccessMethod(amname, relkind string) string {
	switch amname {
	case "heap":
		return "Heap"
	case "ao_row":
		return "AO row"
	case "ao_column":
		return "AO column"
	case "":
		if relkind == "p" {
			return "Partitioned"
		}
		return "Unknown"
	default:
		return amname
	}
}

func formatCompression(compressionType string, level int) string {
	if compressionType == "" || strings.EqualFold(compressionType, "none") {
		return "none"
	}
	if level > 0 {
		return fmt.Sprintf("%s (level %d)", compressionType, level)
	}
	return compressionType
}

func quoteSQLIdentifier(value string) string {
	return `"` + strings.ReplaceAll(value, `"`, `""`) + `"`
}

func buildTableDDL(detail *TableDetail) string {
	var b strings.Builder
	fmt.Fprintf(&b, "CREATE TABLE %s.%s (\n", quoteSQLIdentifier(detail.Schema), quoteSQLIdentifier(detail.Name))
	for i, column := range detail.Columns {
		fmt.Fprintf(&b, "    %s %s", quoteSQLIdentifier(column.Name), column.DataType)
		if column.NotNull {
			b.WriteString(" NOT NULL")
		}
		if column.DefaultExpr != "" {
			fmt.Fprintf(&b, " DEFAULT %s", column.DefaultExpr)
		}
		if i < len(detail.Columns)-1 {
			b.WriteString(",")
		}
		b.WriteString("\n")
	}
	b.WriteString(")")

	if detail.StorageType == "AO row" || detail.StorageType == "AO column" {
		orientation := "row"
		if detail.StorageType == "AO column" {
			orientation = "column"
		}
		fmt.Fprintf(&b, "\nWITH (appendonly=true, orientation=%s", orientation)
		if detail.Compression != "" && detail.Compression != "none" {
			if levelStart := strings.Index(detail.Compression, " (level "); levelStart > 0 {
				fmt.Fprintf(&b, ", compresstype=%s", detail.Compression[:levelStart])
				level := strings.TrimSuffix(strings.TrimPrefix(detail.Compression[levelStart:], " (level "), ")")
				fmt.Fprintf(&b, ", compresslevel=%s", level)
			} else {
				fmt.Fprintf(&b, ", compresstype=%s", detail.Compression)
			}
		}
		b.WriteString(")")
	}
	if detail.Distribution != "" {
		b.WriteString("\n")
		b.WriteString(detail.Distribution)
	}
	if detail.PartitionKey != "" {
		b.WriteString("\nPARTITION BY ")
		b.WriteString(detail.PartitionKey)
	}
	b.WriteString(";\n")

	for _, index := range detail.Indexes {
		b.WriteString("\n")
		b.WriteString(index.Definition)
		b.WriteString(";\n")
	}
	if len(detail.Partitions) > 0 {
		b.WriteString("\n-- partitions:\n")
		for _, partition := range detail.Partitions {
			fmt.Fprintf(&b, "-- %s: %s\n", partition.Name, partition.Bound)
		}
	}
	return b.String()
}
