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
	Database           string `json:"database"`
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

// LockDetailsQ returns the current pg_locks rows from all segments (pg_locks
// already contains the segment rows when queried from the coordinator).
// Relation OIDs are resolved against the database that the query runs in;
// GetLockDetails runs it once per user database so relation names from every
// database are readable. The currently executing connection is excluded so
// the lock view does not describe its own reads.
const LockDetailsQ = `
SELECT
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
LEFT JOIN pg_class c ON c.oid = l.relation
LEFT JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE l.pid <> pg_backend_pid()
ORDER BY l.granted, l.gp_segment_id, l.mppsessionid, l.pid, l.mode
`

// GetLockDetails returns current lock rows from all user databases.
func GetLockDetails(ctx context.Context) ([]LockDetail, error) {
	dbMutex.Lock()
	currentDB := db
	dbMutex.Unlock()
	if currentDB == nil {
		return nil, fmt.Errorf("internal - DB not initialized")
	}

	var databaseNames []string
	if err := currentDB.ExecQuery(ctx, DatabaseListQ, &databaseNames); err != nil {
		return nil, fmt.Errorf("failed to query database list: %w", err)
	}

	all := make([]LockDetail, 0)
	for _, dbName := range databaseNames {
		dbConn, err := connectToDatabase(ctx, currentDB.log, currentDB.config, dbName)
		if err != nil {
			return nil, fmt.Errorf("failed to connect to database %s: %w", dbName, err)
		}

		rows := make([]LockDetail, 0)
		err = execQueryOnCurrentDB(ctx, dbConn, LockDetailsQ, &rows)
		_ = dbConn.db.Close()
		if err != nil {
			return nil, fmt.Errorf("failed to query locks in database %s: %w", dbName, err)
		}

		for i := range rows {
			rows[i].Database = dbName
		}
		all = append(all, rows...)
	}

	return all, nil
}
