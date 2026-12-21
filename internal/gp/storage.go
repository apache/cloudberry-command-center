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
	"time"
)

type StorageDatabase struct {
	Name      string `json:"name" db:"database_name"`
	SizeBytes int64  `json:"sizeBytes" db:"size_bytes"`
}

type StorageSchema struct {
	Database   string `json:"database"`
	Schema     string `json:"schema" db:"schema_name"`
	TableBytes int64  `json:"tableBytes" db:"table_bytes"`
	IndexBytes int64  `json:"indexBytes" db:"index_bytes"`
}

type StorageTable struct {
	Database        string `json:"database"`
	Schema          string `json:"schema" db:"schema_name"`
	Table           string `json:"table" db:"table_name"`
	OID             uint32 `json:"oid" db:"oid"`
	TableBytes      int64  `json:"tableBytes" db:"table_bytes"`
	IndexBytes      int64  `json:"indexBytes" db:"index_bytes"`
	DataBytes       int64  `json:"dataBytes" db:"data_bytes"`
	ToastBytes      int64  `json:"toastBytes" db:"toast_bytes"`
	AdditionalBytes int64  `json:"additionalBytes" db:"additional_bytes"`
}

type StorageSkewSegment struct {
	SegmentID int   `json:"segmentId" db:"segment_id"`
	RowCount  int64 `json:"rowCount" db:"row_count"`
	SizeBytes int64 `json:"sizeBytes" db:"size_bytes"`
}

type StorageSkew struct {
	Database    string               `json:"database"`
	Schema      string               `json:"schema" db:"schema_name"`
	Table       string               `json:"table" db:"table_name"`
	OID         uint32               `json:"oid" db:"oid"`
	Coefficient float64              `json:"coefficient" db:"coefficient"`
	Segments    []StorageSkewSegment `json:"segments"`
}

type StorageWorkfileSegment struct {
	SegmentID int    `json:"segmentId" db:"segment_id"`
	Hostname  string `json:"hostname" db:"hostname"`
	SizeBytes int64  `json:"sizeBytes" db:"size_bytes"`
	NumFiles  int64  `json:"numFiles" db:"num_files"`
}

type StorageWorkfileQuery struct {
	Database  string `json:"database" db:"database_name"`
	PID       int    `json:"pid" db:"pid"`
	SessID    int    `json:"ssid" db:"ssid"`
	Ccnt      int    `json:"ccnt" db:"ccnt"`
	UserName  string `json:"user" db:"user_name"`
	QueryText string `json:"queryText" db:"query_text"`
	SegmentID int    `json:"segmentId" db:"segment_id"`
	SizeBytes int64  `json:"sizeBytes" db:"size_bytes"`
	NumFiles  int64  `json:"numFiles" db:"num_files"`
}

type StorageOverview struct {
	Databases        []StorageDatabase        `json:"databases"`
	Schemas          []StorageSchema          `json:"schemas"`
	Tables           []StorageTable           `json:"tables"`
	Skew             []StorageSkew            `json:"skew"`
	WorkfileSegments []StorageWorkfileSegment `json:"workfileSegments"`
	WorkfileQueries  []StorageWorkfileQuery   `json:"workfileQueries"`
	CollectedAt      time.Time                `json:"collectedAt"`
	// DatabaseErrors lists databases that were skipped because they could
	// not be read; the rest of the overview is still valid.
	DatabaseErrors []DatabaseError `json:"databaseErrors,omitempty"`

	// FromCache and Stale describe the cached snapshot. A stale snapshot is
	// being refreshed in the background.
	FromCache bool `json:"fromCache"`
	Stale     bool `json:"stale"`
	// Skew is computed by a separate, longer-lived background job over the
	// SkewMaxTables largest tables of each database. SkewPending is true
	// until its first run has finished.
	SkewPending     bool            `json:"skewPending"`
	SkewCollectedAt *time.Time      `json:"skewCollectedAt,omitempty"`
	SkewMaxTables   int             `json:"skewMaxTables"`
	SkewErrors      []DatabaseError `json:"skewErrors,omitempty"`
}

// StorageOptions tunes GetStorageOverview.
type StorageOptions struct {
	// SkewMaxTables bounds the skew check to the largest tables per
	// database. Zero turns the skew check off.
	SkewMaxTables int
	// Refresh reloads the catalog snapshot now and starts a background
	// skew run.
	Refresh bool
}

const (
	storageCacheTTL    = 2 * time.Minute
	storageLoadTimeout = 5 * time.Minute
	storageTableLimit  = 50
)

var storageCache = NewSnapshotCache(storageCacheTTL, storageLoadTimeout, collectStorageOverview)

type storageSkewRow struct {
	OID       uint32 `db:"oid"`
	Schema    string `db:"schema_name"`
	Table     string `db:"table_name"`
	SegmentID int    `db:"segment_id"`
	RowCount  int64  `db:"row_count"`
}

type storageSegmentSizeRow struct {
	OID       uint32 `db:"oid"`
	SegmentID int    `db:"segment_id"`
	SizeBytes int64  `db:"size_bytes"`
}

const storageDatabaseSizesQ = `
SELECT sodddatname AS database_name, sodddatsize::bigint AS size_bytes
FROM gp_toolkit.gp_size_of_database
ORDER BY sodddatsize DESC`

const storageSchemaSizesQ = `
SELECT sosdnsp AS schema_name,
       sosdschematablesize::bigint AS table_bytes,
       sosdschemaidxsize::bigint AS index_bytes
FROM gp_toolkit.gp_size_of_schema_disk
ORDER BY sosdschematablesize + sosdschemaidxsize DESC`

const storageTableSizesQ = `
SELECT s.sotaidoid AS oid,
       s.sotaidschemaname AS schema_name,
       s.sotaidtablename AS table_name,
       s.sotaidtablesize::bigint AS table_bytes,
       s.sotaididxsize::bigint AS index_bytes,
       COALESCE(t.sotdsize, 0)::bigint AS data_bytes,
       COALESCE(t.sotdtoastsize, 0)::bigint AS toast_bytes,
       COALESCE(t.sotdadditionalsize, 0)::bigint AS additional_bytes
FROM gp_toolkit.gp_size_of_table_and_indexes_disk s
LEFT JOIN gp_toolkit.gp_size_of_table_disk t ON t.sotdoid = s.sotaidoid
ORDER BY s.sotaidtablesize + s.sotaididxsize DESC
LIMIT 50`

const storageWorkfileSegmentsQ = `
SELECT w.segid AS segment_id,
       COALESCE(g.hostname, '') AS hostname,
       COALESCE(w.size, 0)::bigint AS size_bytes,
       COALESCE(w.numfiles, 0)::bigint AS num_files
FROM gp_toolkit.gp_workfile_usage_per_segment w
LEFT JOIN gp_segment_configuration g ON g.content = w.segid AND g.role = 'p'
ORDER BY w.size DESC, w.segid`

const storageWorkfileQueriesQ = `
SELECT datname AS database_name,
       pid,
       sess_id AS ssid,
       command_cnt AS ccnt,
       usename AS user_name,
       query AS query_text,
       segid AS segment_id,
       COALESCE(size, 0)::bigint AS size_bytes,
       COALESCE(numfiles, 0)::bigint AS num_files
FROM gp_toolkit.gp_workfile_usage_per_query
ORDER BY size DESC, segid, sess_id, command_cnt
LIMIT 100`

// GetStorageOverview returns the Storage page data. The catalog snapshot is
// cached for a short time and shared by concurrent requests; the skew list
// comes from the background skew analysis (see GetSkewAnalysis), so a
// request never waits for rows to be counted.
func GetStorageOverview(ctx context.Context, opts StorageOptions) (*StorageOverview, error) {
	cached, err := storageCache.Get(ctx, opts.Refresh)
	if err != nil {
		return nil, err
	}
	// Copy the cached struct so per-request fields never change the shared
	// snapshot.
	result := *cached.Value
	result.FromCache = cached.FromCache
	result.Stale = cached.Stale
	result.SkewMaxTables = opts.SkewMaxTables
	result.Skew = make([]StorageSkew, 0)
	if opts.SkewMaxTables <= 0 {
		return &result, nil
	}
	cache := skewCacheFor(opts.SkewMaxTables)
	if opts.Refresh {
		cache.refresh()
	}
	skew, ok := cache.Peek()
	if !ok {
		result.SkewPending = true
		return &result, nil
	}
	collectedAt := skew.LoadedAt
	result.SkewCollectedAt = &collectedAt
	result.Skew = topSkewPerDatabase(skew.Value.Tables, storageSkewLimit)
	result.SkewErrors = skew.Value.DatabaseErrors
	return &result, nil
}

// collectStorageOverview gathers the gp_toolkit size snapshots. It connects
// to each user database for catalog-local views (schemas and tables).
// Database sizes and workfile usage are read once from the coordinator
// connection.
func collectStorageOverview(ctx context.Context) (*StorageOverview, error) {
	currentDB, err := currentGPConnection()
	if err != nil {
		return nil, err
	}

	result := &StorageOverview{
		Databases:        make([]StorageDatabase, 0),
		Schemas:          make([]StorageSchema, 0),
		Tables:           make([]StorageTable, 0),
		Skew:             make([]StorageSkew, 0),
		WorkfileSegments: make([]StorageWorkfileSegment, 0),
		WorkfileQueries:  make([]StorageWorkfileQuery, 0),
		CollectedAt:      time.Now(),
	}
	if err = currentDB.ExecQuery(ctx, storageDatabaseSizesQ, &result.Databases); err != nil {
		return nil, fmt.Errorf("query database sizes: %w", err)
	}
	for i := range result.Databases {
		if result.Databases[i].SizeBytes < 0 {
			result.Databases[i].SizeBytes = 0
		}
	}

	databases := make([]string, 0, len(result.Databases))
	for _, database := range result.Databases {
		databases = append(databases, database.Name)
	}
	failures, err := forEachNamedDatabase(ctx, currentDB, databases, func(ctx context.Context, database string, conn *Connection) error {
		schemas, tables, collectErr := collectDatabaseStorage(ctx, conn, database)
		if collectErr != nil {
			return collectErr
		}
		result.Schemas = append(result.Schemas, schemas...)
		result.Tables = append(result.Tables, tables...)
		return nil
	}, skipFailedDatabases)
	if err != nil {
		return nil, fmt.Errorf("collect storage: %w", err)
	}
	result.DatabaseErrors = failures

	if err := currentDB.ExecQuery(ctx, storageWorkfileSegmentsQ, &result.WorkfileSegments); err != nil {
		return nil, fmt.Errorf("query workfile usage per segment: %w", err)
	}
	if err := currentDB.ExecQuery(ctx, storageWorkfileQueriesQ, &result.WorkfileQueries); err != nil {
		return nil, fmt.Errorf("query workfile usage per query: %w", err)
	}

	sort.SliceStable(result.Schemas, func(i, j int) bool {
		return result.Schemas[i].TableBytes+result.Schemas[i].IndexBytes >
			result.Schemas[j].TableBytes+result.Schemas[j].IndexBytes
	})
	sort.SliceStable(result.Tables, func(i, j int) bool {
		return result.Tables[i].TableBytes+result.Tables[i].IndexBytes >
			result.Tables[j].TableBytes+result.Tables[j].IndexBytes
	})
	if len(result.Tables) > storageTableLimit {
		result.Tables = result.Tables[:storageTableLimit]
	}
	return result, nil
}

func collectDatabaseStorage(ctx context.Context, dbConn *Connection, database string) ([]StorageSchema, []StorageTable, error) {
	schemas := make([]StorageSchema, 0)
	if err := queryOnDB(ctx, dbConn, storageSchemaSizesQ, &schemas); err != nil {
		return nil, nil, fmt.Errorf("query schema sizes: %w", err)
	}
	for i := range schemas {
		schemas[i].Database = database
	}

	tables := make([]StorageTable, 0)
	if err := queryOnDB(ctx, dbConn, storageTableSizesQ, &tables); err != nil {
		return nil, nil, fmt.Errorf("query table sizes: %w", err)
	}
	for i := range tables {
		tables[i].Database = database
	}
	return schemas, tables, nil
}
