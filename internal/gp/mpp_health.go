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
	"time"
)

// XIDWraparoundLimit is the 32-bit transaction ID age at which PostgreSQL
// enters wraparound trouble.
const XIDWraparoundLimit int64 = 1<<31 - 1

// XIDAgeDatabase is the worst XID age observed for one database across the
// coordinator and all segments.
type XIDAgeDatabase struct {
	Database          string  `json:"database" db:"database"`
	XIDAge            int64   `json:"xidAge" db:"xid_age"`
	MXIDAge           int64   `json:"mxidAge" db:"mxid_age"`
	XIDWraparoundPct  float64 `json:"xidWraparoundPercent" db:"-"`
	MXIDWraparoundPct float64 `json:"mxidWraparoundPercent" db:"-"`
	WraparoundPct     float64 `json:"wraparoundPercent" db:"-"` // worst of XID and MXID
	RemainingTxns     int64   `json:"remaining" db:"-"`
}

// XIDAgeReport is the read-only cluster-wide database wraparound snapshot.
type XIDAgeReport struct {
	GeneratedAt              time.Time        `json:"generatedAt"`
	WraparoundLimit          int64            `json:"wraparoundLimit"`
	MaxXIDAge                int64            `json:"maxXidAge"`
	MaxMXIDAge               int64            `json:"maxMxidAge"`
	MaxXIDWraparoundPercent  float64          `json:"maxXidWraparoundPercent"`
	MaxMXIDWraparoundPercent float64          `json:"maxMxidWraparoundPercent"`
	MaxWraparoundPercent     float64          `json:"maxWraparoundPercent"` // worst of XID and MXID
	Databases                []XIDAgeDatabase `json:"databases"`
}

const XIDAgeQ = `
WITH all_databases AS (
    SELECT datname,
           age(datfrozenxid)::bigint AS xid_age,
           mxid_age(datminmxid)::bigint AS mxid_age
    FROM pg_database
    UNION ALL
    SELECT datname,
           age(datfrozenxid)::bigint AS xid_age,
           mxid_age(datminmxid)::bigint AS mxid_age
    FROM gp_dist_random('pg_database')
)
SELECT datname AS database,
       MAX(xid_age)::bigint AS xid_age,
       MAX(mxid_age)::bigint AS mxid_age
FROM all_databases
GROUP BY datname
ORDER BY xid_age DESC, database`

// GetClusterXIDAge returns the worst XID/MXID age per database across the
// coordinator and every segment.
func GetClusterXIDAge(ctx context.Context, durability time.Duration) (*XIDAgeReport, error) {
	cachedItem, ok := GetCachedItem(XIDAgeConfig)
	if ok && checkCacheItem(cachedItem, durability) {
		if report, ok := cachedItem.ItemValue.(*XIDAgeReport); ok {
			return report, nil
		}
	}

	rows := make([]XIDAgeDatabase, 0)
	if db == nil {
		return nil, fmt.Errorf("internal - DB not initialized")
	}
	if err := db.ExecQuery(ctx, XIDAgeQ, &rows); err != nil {
		return nil, fmt.Errorf("query cluster XID age: %w", err)
	}

	report := buildXIDAgeReport(time.Now(), rows)

	SetCachedItem(XIDAgeConfig, &CacheItem{
		ItemValue:   report,
		Status:      CacheOk,
		RefreshDate: time.Now(),
	})
	return report, nil
}

func buildXIDAgeReport(now time.Time, rows []XIDAgeDatabase) *XIDAgeReport {
	report := &XIDAgeReport{
		GeneratedAt:     now,
		WraparoundLimit: XIDWraparoundLimit,
		Databases:       rows,
	}
	for i := range report.Databases {
		row := &report.Databases[i]
		if row.XIDAge < 0 {
			row.XIDAge = 0
		}
		if row.MXIDAge < 0 {
			row.MXIDAge = 0
		}
		row.XIDWraparoundPct = xidWraparoundPercent(row.XIDAge)
		row.MXIDWraparoundPct = xidWraparoundPercent(row.MXIDAge)
		row.WraparoundPct = math.Max(row.XIDWraparoundPct, row.MXIDWraparoundPct)
		row.RemainingTxns = min(
			maxInt64(XIDWraparoundLimit-row.XIDAge, 0),
			maxInt64(XIDWraparoundLimit-row.MXIDAge, 0),
		)
		if row.XIDAge > report.MaxXIDAge {
			report.MaxXIDAge = row.XIDAge
		}
		if row.MXIDAge > report.MaxMXIDAge {
			report.MaxMXIDAge = row.MXIDAge
		}
		if row.XIDWraparoundPct > report.MaxXIDWraparoundPercent {
			report.MaxXIDWraparoundPercent = row.XIDWraparoundPct
		}
		if row.MXIDWraparoundPct > report.MaxMXIDWraparoundPercent {
			report.MaxMXIDWraparoundPercent = row.MXIDWraparoundPct
		}
	}
	report.MaxWraparoundPercent = math.Max(
		report.MaxXIDWraparoundPercent,
		report.MaxMXIDWraparoundPercent,
	)
	return report
}

// ReplicationStream describes one gp_stat_replication row, joined to the
// primary and mirror host names. LSN lag fields may be NULL when there is no
// recent WAL activity; pointer fields preserve that distinction.
type ReplicationStream struct {
	Content          int32    `json:"content" db:"content"`
	PrimaryHost      string   `json:"primaryHost" db:"primary_host"`
	MirrorHost       string   `json:"mirrorHost" db:"mirror_host"`
	State            string   `json:"state" db:"state"`
	SyncState        string   `json:"syncState" db:"sync_state"`
	SyncError        string   `json:"syncError" db:"sync_error"`
	WriteLagSeconds  *float64 `json:"writeLagSeconds" db:"write_lag_seconds"`
	FlushLagSeconds  *float64 `json:"flushLagSeconds" db:"flush_lag_seconds"`
	ReplayLagSeconds *float64 `json:"replayLagSeconds" db:"replay_lag_seconds"`
	SentLSN          string   `json:"sentLsn" db:"sent_lsn"`
	WriteLSN         string   `json:"writeLsn" db:"write_lsn"`
	FlushLSN         string   `json:"flushLsn" db:"flush_lsn"`
	ReplayLSN        string   `json:"replayLsn" db:"replay_lsn"`
}

type ReplicationSummary struct {
	Streams             int     `json:"streams"`
	Streaming           int     `json:"streaming"`
	Synchronized        int     `json:"synchronized"`
	NotSynchronized     int     `json:"notSynchronized"`
	MaxReplayLagSeconds float64 `json:"maxReplayLagSeconds"`
}

type ReplicationReport struct {
	GeneratedAt time.Time           `json:"generatedAt"`
	Summary     ReplicationSummary  `json:"summary"`
	Streams     []ReplicationStream `json:"streams"`
}

const replicationLagQ = `
SELECT
    r.gp_segment_id AS content,
    COALESCE(p.hostname, '') AS primary_host,
    COALESCE(m.hostname, '') AS mirror_host,
    COALESCE(r.state, '') AS state,
    COALESCE(r.sync_state, '') AS sync_state,
    COALESCE(r.sync_error, '') AS sync_error,
    EXTRACT(EPOCH FROM r.write_lag)::double precision AS write_lag_seconds,
    EXTRACT(EPOCH FROM r.flush_lag)::double precision AS flush_lag_seconds,
    EXTRACT(EPOCH FROM r.replay_lag)::double precision AS replay_lag_seconds,
    COALESCE(r.sent_lsn::text, '') AS sent_lsn,
    COALESCE(r.write_lsn::text, '') AS write_lsn,
    COALESCE(r.flush_lsn::text, '') AS flush_lsn,
    COALESCE(r.replay_lsn::text, '') AS replay_lsn
FROM gp_stat_replication r
LEFT JOIN gp_segment_configuration p
    ON p.content = r.gp_segment_id AND p.role = 'p'
LEFT JOIN gp_segment_configuration m
    ON m.content = r.gp_segment_id AND m.role = 'm'
ORDER BY r.gp_segment_id`

// GetClusterReplication returns the WAL-sender state and lag from each
// primary (or coordinator) to its mirror (or standby coordinator).
func GetClusterReplication(ctx context.Context, durability time.Duration) (*ReplicationReport, error) {
	cachedItem, ok := GetCachedItem(ReplicationConfig)
	if ok && checkCacheItem(cachedItem, durability) {
		if report, ok := cachedItem.ItemValue.(*ReplicationReport); ok {
			return report, nil
		}
	}

	streams := make([]ReplicationStream, 0)
	if db == nil {
		return nil, fmt.Errorf("internal - DB not initialized")
	}
	if err := db.ExecQuery(ctx, replicationLagQ, &streams); err != nil {
		return nil, fmt.Errorf("query cluster replication lag: %w", err)
	}

	report := &ReplicationReport{
		GeneratedAt: time.Now(),
		Streams:     streams,
		Summary:     ReplicationSummary{Streams: len(streams)},
	}
	for _, stream := range streams {
		if stream.State == "streaming" {
			report.Summary.Streaming++
		}
		if stream.SyncState == "sync" {
			report.Summary.Synchronized++
		}
		if stream.ReplayLagSeconds != nil && *stream.ReplayLagSeconds > report.Summary.MaxReplayLagSeconds {
			report.Summary.MaxReplayLagSeconds = *stream.ReplayLagSeconds
		}
	}
	report.Summary.NotSynchronized = report.Summary.Streams - report.Summary.Synchronized
	report.Summary.MaxReplayLagSeconds = math.Round(report.Summary.MaxReplayLagSeconds*1000) / 1000

	SetCachedItem(ReplicationConfig, &CacheItem{
		ItemValue:   report,
		Status:      CacheOk,
		RefreshDate: time.Now(),
	})
	return report, nil
}

type VacuumProgressItem struct {
	SegmentID          int32  `json:"segmentId" db:"gp_segment_id"`
	PID                int32  `json:"pid" db:"pid"`
	Database           string `json:"database" db:"datname"`
	Relation           string `json:"relation" db:"relation"`
	Phase              string `json:"phase" db:"phase"`
	HeapBlocksTotal    int64  `json:"heapBlocksTotal" db:"heap_blks_total"`
	HeapBlocksScanned  int64  `json:"heapBlocksScanned" db:"heap_blks_scanned"`
	HeapBlocksVacuumed int64  `json:"heapBlocksVacuumed" db:"heap_blks_vacuumed"`
	IndexVacuumCount   int64  `json:"indexVacuumCount" db:"index_vacuum_count"`
	MaxDeadTuples      int64  `json:"maxDeadTuples" db:"max_dead_tuples"`
	NumDeadTuples      int64  `json:"numDeadTuples" db:"num_dead_tuples"`
}

type VacuumProgressReport struct {
	GeneratedAt       time.Time            `json:"generatedAt"`
	InProgress        int                  `json:"inProgress"`
	AutovacuumWorkers int                  `json:"autovacuumWorkers"`
	Progress          []VacuumProgressItem `json:"progress"`
}

const vacuumProgressQ = `
WITH all_progress AS (
    SELECT -1::int4 AS gp_segment_id,
           pid,
           COALESCE(datname, '') AS datname,
           relid::regclass::text AS relation,
           COALESCE(phase, '') AS phase,
           heap_blks_total,
           heap_blks_scanned,
           heap_blks_vacuumed,
           index_vacuum_count,
           max_dead_tuples,
           num_dead_tuples
    FROM pg_stat_progress_vacuum
    UNION ALL
    SELECT p.gp_segment_id,
           p.pid,
           COALESCE(p.datname, '') AS datname,
           p.relid::regclass::text AS relation,
           COALESCE(p.phase, '') AS phase,
           p.heap_blks_total,
           p.heap_blks_scanned,
           p.heap_blks_vacuumed,
           p.index_vacuum_count,
           p.max_dead_tuples,
           p.num_dead_tuples
    FROM gp_dist_random('pg_stat_progress_vacuum') p
)
SELECT gp_segment_id,
       pid,
       datname,
       relation,
       phase,
       heap_blks_total,
       heap_blks_scanned,
       heap_blks_vacuumed,
       index_vacuum_count,
       max_dead_tuples,
       num_dead_tuples
FROM all_progress
ORDER BY gp_segment_id, pid`

const vacuumWorkersQ = `
SELECT count(*)::bigint AS autovacuum_workers
FROM gp_stat_activity
WHERE backend_type = 'autovacuum worker'`

// GetVacuumProgress returns current per-segment vacuum progress plus the
// number of active autovacuum workers.
func GetVacuumProgress(ctx context.Context, durability time.Duration) (*VacuumProgressReport, error) {
	cachedItem, ok := GetCachedItem(VacuumProgressConfig)
	if ok && checkCacheItem(cachedItem, durability) {
		if report, ok := cachedItem.ItemValue.(*VacuumProgressReport); ok {
			return report, nil
		}
	}

	if db == nil {
		return nil, fmt.Errorf("internal - DB not initialized")
	}
	progress := make([]VacuumProgressItem, 0)
	if err := db.ExecQuery(ctx, vacuumProgressQ, &progress); err != nil {
		return nil, fmt.Errorf("query vacuum progress: %w", err)
	}
	workerRows := make([]struct {
		AutovacuumWorkers int64 `db:"autovacuum_workers"`
	}, 0)
	if err := db.ExecQuery(ctx, vacuumWorkersQ, &workerRows); err != nil {
		return nil, fmt.Errorf("query autovacuum workers: %w", err)
	}
	workerCount := int64(0)
	if len(workerRows) > 0 {
		workerCount = workerRows[0].AutovacuumWorkers
	}

	report := &VacuumProgressReport{
		GeneratedAt:       time.Now(),
		InProgress:        len(progress),
		AutovacuumWorkers: int(workerCount),
		Progress:          progress,
	}
	SetCachedItem(VacuumProgressConfig, &CacheItem{
		ItemValue:   report,
		Status:      CacheOk,
		RefreshDate: time.Now(),
	})
	return report, nil
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

func xidWraparoundPercent(age int64) float64 {
	return math.Round(float64(age)/float64(XIDWraparoundLimit)*100*1e8) / 1e8
}
