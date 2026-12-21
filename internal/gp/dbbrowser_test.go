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

	"github.com/stretchr/testify/assert"
)

func TestBuildTableDDL(t *testing.T) {
	detail := &TableDetail{
		Schema: "public",
		Name:   "orders",
		Columns: []TableColumn{
			{Name: "id", DataType: "integer", NotNull: true},
			{Name: "label", DataType: "text", DefaultExpr: "'demo'::text"},
		},
		Distribution: "DISTRIBUTED BY (id)",
		PartitionKey: "RANGE (created_at)",
		Indexes: []TableIndex{
			{Definition: "CREATE INDEX orders_id_idx ON public.orders USING btree (id)"},
		},
		Partitions: []TablePartition{
			{Name: "p_2026", Bound: "FOR VALUES FROM ('2026-01-01') TO ('2027-01-01')"},
		},
	}
	ddl := buildTableDDL(detail)
	assert.Contains(t, ddl, `CREATE TABLE "public"."orders"`)
	assert.Contains(t, ddl, `"id" integer NOT NULL`)
	assert.Contains(t, ddl, `"label" text DEFAULT 'demo'::text`)
	assert.Contains(t, ddl, "DISTRIBUTED BY (id)")
	assert.Contains(t, ddl, "PARTITION BY RANGE (created_at)")
	assert.Contains(t, ddl, "CREATE INDEX orders_id_idx")
	assert.Contains(t, ddl, "-- p_2026:")
}

func TestBuildTableDDLAOTable(t *testing.T) {
	detail := &TableDetail{
		Schema:       "public",
		Name:         "events",
		StorageType:  "AO column",
		Compression:  "zlib (level 5)",
		Distribution: "DISTRIBUTED BY (id)",
		Columns:      []TableColumn{{Name: "id", DataType: "integer"}},
	}
	ddl := buildTableDDL(detail)
	assert.Contains(t, ddl, "WITH (appendonly=true, orientation=column, compresstype=zlib, compresslevel=5)")
	assert.False(t, strings.Contains(ddl, "compresstype=zlib (level 5)"))
}

func TestStorageTypeHelpers(t *testing.T) {
	assert.Equal(t, "Heap", describeAccessMethod("heap", "r"))
	assert.Equal(t, "AO row", describeAccessMethod("ao_row", "r"))
	assert.Equal(t, "AO column", describeAccessMethod("ao_column", "r"))
	assert.Equal(t, "Partitioned", describeAccessMethod("", "p"))
	assert.Equal(t, "zlib (level 5)", formatCompression("zlib", 5))
	assert.Equal(t, "none", formatCompression("none", 0))
}

func TestBuildDatabaseObjectKeepsPartitionCount(t *testing.T) {
	object := buildDatabaseObject("db1", []dbTreeTableRow{
		{SchemaName: "sales", TableName: "orders", OID: 10, RelKind: "p", PartitionCount: 365},
		{SchemaName: "public", TableName: "users", OID: 11, RelKind: "r"},
		{SchemaName: "sales", TableName: "items", OID: 12, RelKind: "r"},
	})
	assert.Equal(t, "db1", object.Name)
	assert.Empty(t, object.Error)
	assert.Len(t, object.Schemas, 2)
	assert.Equal(t, "public", object.Schemas[0].Name)
	assert.Equal(t, "sales", object.Schemas[1].Name)
	assert.Len(t, object.Schemas[1].Tables, 2)
	assert.Equal(t, int64(365), object.Schemas[1].Tables[0].PartitionCount)
	assert.Equal(t, int64(0), object.Schemas[0].Tables[0].PartitionCount)
}

func TestDatabaseTreeQueryCollapsesPartitions(t *testing.T) {
	assert.Contains(t, dbTreeTablesQ, "NOT c.relispartition")
	assert.Contains(t, dbTreeTablesQ, "pg_partition_tree")
}
