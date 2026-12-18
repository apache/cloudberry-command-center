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
	"time"
)

type PXFActivity struct {
	SegmentID    int        `json:"segmentId" db:"segment_id"`
	SessionID    int        `json:"sessionId" db:"session_id"`
	CommandCount int        `json:"commandCount" db:"command_count"`
	XID          string     `json:"xid" db:"xid"`
	Operation    string     `json:"operation" db:"operation"`
	UserName     string     `json:"user" db:"usename"`
	Server       string     `json:"server" db:"server"`
	Profile      string     `json:"profile" db:"profile"`
	SchemaName   string     `json:"schemaName" db:"schema_name"`
	TableName    string     `json:"tableName" db:"table_name"`
	DataSource   string     `json:"dataSource" db:"data_source"`
	QueryStart   *time.Time `json:"queryStart" db:"query_start"`
	PXFHost      string     `json:"pxfHost" db:"pxf_host"`
}

type PXFActivityReport struct {
	Available        bool          `json:"available"`
	Database         string        `json:"database,omitempty"`
	ExtensionVersion string        `json:"extensionVersion,omitempty"`
	Activities       []PXFActivity `json:"activities"`
	Message          string        `json:"message,omitempty"`
}

const pxfActivityQ = `
SELECT segment_id,
       session_id,
       command_count,
       COALESCE(xid, '') AS xid,
       COALESCE(operation, '') AS operation,
       COALESCE(usename, '') AS usename,
       COALESCE(server, '') AS server,
       COALESCE(profile, '') AS profile,
       COALESCE(schema_name, '') AS schema_name,
       COALESCE(table_name, '') AS table_name,
       COALESCE(data_source, '') AS data_source,
       query_start,
       COALESCE(pxf_host, '') AS pxf_host
FROM pxf_stat_activity
ORDER BY query_start DESC NULLS LAST, session_id, command_count, segment_id
LIMIT 200`

type pxfViewCheck struct {
	Name string `db:"name"`
}

type pxfExtensionCheck struct {
	Version string `db:"version"`
}

// GetPXFActivity returns currently active PXF requests from pxf_stat_activity.
// The view is installed per database by the pxf extension; search the current
// database first and then the other user databases until one has it.
func GetPXFActivity(ctx context.Context) (*PXFActivityReport, error) {
	currentDB, err := currentGPConnection()
	if err != nil {
		return nil, err
	}
	names, err := databaseNames(ctx, currentDB)
	if err != nil {
		return nil, err
	}

	firstErr := ""
	for _, database := range names {
		conn, err := connectToDatabase(ctx, currentDB.log, currentDB.config, database)
		if err != nil {
			if firstErr == "" {
				firstErr = fmt.Sprintf("connect to database %s: %v", database, err)
			}
			continue
		}
		checks := make([]pxfViewCheck, 0)
		err = queryOnDB(ctx, conn, `SELECT COALESCE(to_regclass('pxf_stat_activity')::text, '') AS name`, &checks)
		if err != nil {
			_ = conn.db.Close()
			continue
		}
		if len(checks) == 0 || checks[0].Name == "" {
			_ = conn.db.Close()
			continue
		}

		report := &PXFActivityReport{
			Available:  true,
			Database:   database,
			Activities: make([]PXFActivity, 0),
		}
		exts := make([]pxfExtensionCheck, 0)
		if err := queryOnDB(ctx, conn, `SELECT COALESCE(extversion, '') AS version FROM pg_extension WHERE extname = 'pxf'`, &exts); err == nil && len(exts) > 0 {
			report.ExtensionVersion = exts[0].Version
		}
		if err := queryOnDB(ctx, conn, pxfActivityQ, &report.Activities); err != nil {
			report.Message = fmt.Sprintf("pxf_stat_activity query failed: %v", err)
		}
		_ = conn.db.Close()
		return report, nil
	}

	message := "No database has the pxf_stat_activity view. Install the PXF extension in a database to enable activity monitoring."
	if firstErr != "" {
		message = fmt.Sprintf("Could not inspect databases for pxf_stat_activity: %s", firstErr)
	}
	return &PXFActivityReport{Available: false, Activities: make([]PXFActivity, 0), Message: message}, nil
}
