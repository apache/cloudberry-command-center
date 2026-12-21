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
	"strings"
	"testing"
)

// pg_locks is instance-wide. The per-database pass must only return locks of
// the database it runs in, and the shared pass only database-less locks;
// otherwise GetLockDetails multiplies every lock by the number of databases.
func TestLockQueriesPartitionPgLocksByDatabase(t *testing.T) {
	// The WHERE-clause filter, not the pg_class join condition that reuses it.
	perDatabase := "\n  AND l.database = (SELECT oid FROM pg_database WHERE datname = current_database())"
	if !strings.Contains(LockDetailsQ, perDatabase) {
		t.Fatalf("LockDetailsQ must filter on the current database:\n%s", LockDetailsQ)
	}
	if strings.Contains(SharedLockDetailsQ, perDatabase) {
		t.Fatalf("SharedLockDetailsQ must not filter on the current database")
	}
	if !strings.Contains(SharedLockDetailsQ, "l.database IS NULL OR l.database = 0") {
		t.Fatalf("SharedLockDetailsQ must select database-less locks:\n%s", SharedLockDetailsQ)
	}
	// Locks in databases that are not visited one by one (template1 is a
	// common lock-demo target) must still be reported by the shared pass.
	if !strings.Contains(SharedLockDetailsQ, "l.database NOT IN (SELECT oid FROM pg_database WHERE "+lockDatabasesPredicate+")") {
		t.Fatalf("SharedLockDetailsQ must include locks of unvisited databases:\n%s", SharedLockDetailsQ)
	}
	if !strings.Contains(DatabaseListQ, lockDatabasesPredicate) {
		t.Fatalf("lockDatabasesPredicate drifted from DatabaseListQ:\n%s", DatabaseListQ)
	}
	// Relation OIDs are per database; only resolve them where they are valid.
	if !strings.Contains(SharedLockDetailsQ, "AND (l.database = 0 OR l.database = (SELECT oid FROM pg_database WHERE datname = current_database()))") {
		t.Fatalf("SharedLockDetailsQ must not resolve foreign relation OIDs:\n%s", SharedLockDetailsQ)
	}
	for name, query := range map[string]string{"LockDetailsQ": LockDetailsQ, "SharedLockDetailsQ": SharedLockDetailsQ} {
		if !strings.Contains(query, "l.pid <> pg_backend_pid()") || !strings.Contains(query, "ORDER BY") {
			t.Fatalf("%s lost its base predicate or ordering:\n%s", name, query)
		}
	}
}
