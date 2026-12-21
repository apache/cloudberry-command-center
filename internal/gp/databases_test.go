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
	"testing"

	"github.com/apache/cloudberry-command-center/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// stubOpenDatabase replaces openDatabase for one test. Databases listed in
// unreachable fail to connect; every other one gets a connection without a
// *sqlx.DB, which is enough for callbacks that do not query.
func stubOpenDatabase(t *testing.T, unreachable ...string) {
	t.Helper()
	old := openDatabase
	failing := make(map[string]bool, len(unreachable))
	for _, name := range unreachable {
		failing[name] = true
	}
	openDatabase = func(_ context.Context, base *Connection, database string) (*Connection, error) {
		if failing[database] {
			return nil, errors.New("failed to connect to database " + database + ": refused")
		}
		return NewConnection(base.log, base.config, nil), nil
	}
	t.Cleanup(func() { openDatabase = old })
}

func testBaseConnection() *Connection {
	return NewConnection(zap.NewNop().Sugar(), &config.PGConfig{}, nil)
}

func TestForEachNamedDatabaseSkipsFailures(t *testing.T) {
	stubOpenDatabase(t, "down")
	visited := make([]string, 0)
	failures, err := forEachNamedDatabase(context.Background(), testBaseConnection(),
		[]string{"a", "down", "broken", "b"},
		func(_ context.Context, name string, _ *Connection) error {
			if name == "broken" {
				return errors.New("query failed")
			}
			visited = append(visited, name)
			return nil
		}, skipFailedDatabases)
	require.NoError(t, err)
	assert.Equal(t, []string{"a", "b"}, visited)
	require.Len(t, failures, 2)
	assert.Equal(t, "down", failures[0].Database)
	assert.Contains(t, failures[0].Error, "refused")
	assert.Equal(t, DatabaseError{Database: "broken", Error: "query failed"}, failures[1])
}

func TestForEachNamedDatabaseFailFast(t *testing.T) {
	stubOpenDatabase(t)
	visited := 0
	_, err := forEachNamedDatabase(context.Background(), testBaseConnection(),
		[]string{"a", "b", "c"},
		func(_ context.Context, name string, _ *Connection) error {
			visited++
			if name == "b" {
				return errors.New("query failed")
			}
			return nil
		}, failOnDatabaseError)
	require.EqualError(t, err, "query failed")
	assert.Equal(t, 2, visited)
}

func TestForEachNamedDatabaseStopsEarly(t *testing.T) {
	stubOpenDatabase(t)
	visited := 0
	failures, err := forEachNamedDatabase(context.Background(), testBaseConnection(),
		[]string{"a", "b", "c"},
		func(_ context.Context, _ string, _ *Connection) error {
			visited++
			return errStopDatabaseScan
		}, skipFailedDatabases)
	require.NoError(t, err)
	assert.Empty(t, failures)
	assert.Equal(t, 1, visited)
}

func TestForEachNamedDatabaseStopsOnCancelledContext(t *testing.T) {
	stubOpenDatabase(t)
	ctx, cancel := context.WithCancel(context.Background())
	visited := 0
	_, err := forEachNamedDatabase(ctx, testBaseConnection(),
		[]string{"a", "b"},
		func(_ context.Context, _ string, _ *Connection) error {
			visited++
			cancel()
			return nil
		}, skipFailedDatabases)
	require.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, 1, visited)
}
