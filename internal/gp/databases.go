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
)

// DatabaseError describes a database that was skipped while building a
// cluster-wide result. APIs return the list next to the partial result so the
// UI can say which databases are missing instead of failing the whole page.
type DatabaseError struct {
	Database string `json:"database"`
	Error    string `json:"error"`
}

// databaseErrorPolicy decides what forEachDatabase does when a database
// cannot be connected to or the callback fails for it.
type databaseErrorPolicy int

const (
	// skipFailedDatabases records the failure and moves on to the next
	// database. This is the default for read-only overview pages.
	skipFailedDatabases databaseErrorPolicy = iota
	// failOnDatabaseError stops at the first failure and returns it.
	failOnDatabaseError
)

// errStopDatabaseScan can be returned by a databaseFunc to stop the loop
// early without reporting an error (for example once a match was found).
var errStopDatabaseScan = errors.New("stop database scan")

// databaseFunc runs against one database. conn is a temporary connection to
// that database and is closed by forEachDatabase after the call.
type databaseFunc func(ctx context.Context, database string, conn *Connection) error

// openDatabase opens a temporary connection to a database. It is a variable
// so tests can replace it.
var openDatabase = func(ctx context.Context, base *Connection, database string) (*Connection, error) {
	return connectToDatabase(ctx, base.log, base.config, database)
}

// closeTemporary closes a connection created by connectToDatabase.
func (c *Connection) closeTemporary() {
	if c != nil && c.db != nil {
		_ = c.db.Close()
	}
}

// forEachDatabase lists the user databases (DatabaseListQ) on the default
// connection and runs fn against each one.
func forEachDatabase(ctx context.Context, fn databaseFunc, policy databaseErrorPolicy) ([]DatabaseError, error) {
	currentDB, err := currentGPConnection()
	if err != nil {
		return nil, err
	}
	names, err := databaseNames(ctx, currentDB)
	if err != nil {
		return nil, err
	}
	return forEachNamedDatabase(ctx, currentDB, names, fn, policy)
}

// forEachNamedDatabase connects to each database in names, runs fn and closes
// the connection again. With skipFailedDatabases a failing database is logged
// and returned in the error list; the loop only stops early when the context
// is done or fn returns errStopDatabaseScan.
func forEachNamedDatabase(ctx context.Context, base *Connection, names []string, fn databaseFunc, policy databaseErrorPolicy) ([]DatabaseError, error) {
	failures := make([]DatabaseError, 0)
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return failures, err
		}
		conn, err := openDatabase(ctx, base, name)
		if err == nil {
			err = fn(ctx, name, conn)
			conn.closeTemporary()
		}
		if errors.Is(err, errStopDatabaseScan) {
			return failures, nil
		}
		if err == nil {
			continue
		}
		if policy == failOnDatabaseError {
			return failures, err
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return failures, fmt.Errorf("database %s: %w", name, err)
		}
		if base != nil && base.log != nil {
			base.log.Warnf("skipping database %s: %v", name, err)
		}
		failures = append(failures, DatabaseError{Database: name, Error: err.Error()})
	}
	return failures, nil
}

// queryOnDB runs a query on a temporary per-database connection. Do not use
// it for the default connection; use Connection.ExecQuery there, which
// reconnects after a database restart.
func queryOnDB(ctx context.Context, conn *Connection, query string, dest interface{}, args ...interface{}) error {
	if conn == nil || conn.db == nil {
		return fmt.Errorf("not initialized connection")
	}
	if err := conn.db.SelectContext(ctx, dest, query, args...); err != nil {
		conn.log.Warnf("got error %v while select %v", err, query)
		return err
	}
	return nil
}

func currentGPConnection() (*Connection, error) {
	dbMutex.Lock()
	currentDB := db
	dbMutex.Unlock()
	if currentDB == nil {
		return nil, fmt.Errorf("internal - DB not initialized")
	}
	return currentDB, nil
}

func databaseNames(ctx context.Context, currentDB *Connection) ([]string, error) {
	names := make([]string, 0)
	if err := currentDB.ExecQuery(ctx, DatabaseListQ, &names); err != nil {
		return nil, fmt.Errorf("query database list: %w", err)
	}
	return names, nil
}
