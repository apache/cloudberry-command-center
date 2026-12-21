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
)

// LockDetail is one row from pg_locks, with relation names resolved in the
// database that owns the lock. pg_locks reports one row per segment, so a
// single logical lock can produce several rows with different SegmentID
// values.
type LockDetail struct {
	Database           string `json:"database" db:"database"`
	SegmentID          int    `json:"segmentId" db:"segment_id"`
	SessionID          int64  `json:"sessionId" db:"session_id"`
	PID                int    `json:"pid" db:"pid"`
	LockType           string `json:"lockType" db:"locktype"`
	Relation           string `json:"relation" db:"relation"`
	Schema             string `json:"schema" db:"schema"`
	RelationOID        string `json:"relationOid" db:"relation_oid"`
	Mode               string `json:"mode" db:"mode"`
	Granted            bool   `json:"granted" db:"granted"`
	TransactionID      string `json:"transactionId" db:"transaction_id"`
	VirtualXID         string `json:"virtualXid" db:"virtual_xid"`
	VirtualTransaction string `json:"virtualTransaction" db:"virtual_transaction"`
}

// lockDatabasesPredicate matches the databases that GetLockDetails visits one by
// one. It must stay in step with DatabaseListQ.
const lockDatabasesPredicate = `datallowconn = true AND (datistemplate = false OR datname = 'postgres')`

// lockDetailsSelect reads pg_locks rows from all segments (pg_locks already
// contains the segment rows when queried from the coordinator). Relation OIDs
// are resolved against the database the query runs in, and the currently
// executing connection is excluded so the view does not describe its own reads.
//
// pg_locks is instance-wide, not per database, so every query that uses it
// must also filter on l.database: otherwise running it once per database
// returns every lock N times and resolves foreign relation OIDs against the
// wrong pg_class.
const lockDetailsSelect = `
SELECT
  COALESCE(d.datname, '') AS database,
  l.gp_segment_id AS segment_id,
  l.mppsessionid AS session_id,
  l.pid,
  l.locktype,
  COALESCE(c.relname, '') AS relation,
  COALESCE(n.nspname, '') AS schema,
  COALESCE(l.relation::text, '') AS relation_oid,
  l.mode,
  l.granted,
  COALESCE(l.transactionid::text, '') AS transaction_id,
  COALESCE(l.virtualxid::text, '') AS virtual_xid,
  COALESCE(l.virtualtransaction, '') AS virtual_transaction
FROM pg_locks l
LEFT JOIN pg_database d ON d.oid = l.database
LEFT JOIN pg_class c ON c.oid = l.relation
  AND (l.database = 0 OR l.database = (SELECT oid FROM pg_database WHERE datname = current_database()))
LEFT JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE l.pid <> pg_backend_pid()
`

const lockDetailsOrder = `
ORDER BY l.granted, l.gp_segment_id, l.mppsessionid, l.pid, l.mode
`

// LockDetailsQ returns the locks that belong to the current database. It runs
// once per user database so relation names from every database are readable.
const LockDetailsQ = lockDetailsSelect + `
  AND l.database = (SELECT oid FROM pg_database WHERE datname = current_database())
` + lockDetailsOrder

// SharedLockDetailsQ returns, in one pass, every lock the per-database pass
// does not visit: locks not tied to a database (transaction IDs, virtual XIDs,
// shared catalogs with database 0) and locks in databases outside the visited
// list, such as template1. Shared catalogs exist in every pg_class, so their
// names resolve; relation names in unvisited databases stay empty (the OID is
// still reported) because Command Center does not connect to template
// databases: an open connection to template1 makes CREATE DATABASE fail.
const SharedLockDetailsQ = lockDetailsSelect + `
  AND (l.database IS NULL OR l.database = 0
       OR l.database NOT IN (SELECT oid FROM pg_database WHERE ` + lockDatabasesPredicate + `))
` + lockDetailsOrder

// GetLockDetails returns current lock rows from all user databases. It stops
// at the first database that cannot be read: a partial lock list could hide
// the blocker the user is looking for.
func GetLockDetails(ctx context.Context) ([]LockDetail, error) {
	currentDB, err := currentGPConnection()
	if err != nil {
		return nil, err
	}

	var databaseNames []string
	if err = currentDB.ExecQuery(ctx, DatabaseListQ, &databaseNames); err != nil {
		return nil, fmt.Errorf("failed to query database list: %w", err)
	}

	all := make([]LockDetail, 0)
	shared := make([]LockDetail, 0)
	if err = currentDB.ExecQuery(ctx, SharedLockDetailsQ, &shared); err != nil {
		return nil, fmt.Errorf("failed to query shared locks: %w", err)
	}
	all = append(all, shared...)

	_, err = forEachNamedDatabase(ctx, currentDB, databaseNames, func(ctx context.Context, dbName string, conn *Connection) error {
		rows := make([]LockDetail, 0)
		if queryErr := queryOnDB(ctx, conn, LockDetailsQ, &rows); queryErr != nil {
			return fmt.Errorf("failed to query locks in database %s: %w", dbName, queryErr)
		}
		for i := range rows {
			rows[i].Database = dbName
		}
		all = append(all, rows...)
		return nil
	}, failOnDatabaseError)
	if err != nil {
		return nil, err
	}
	return all, nil
}
