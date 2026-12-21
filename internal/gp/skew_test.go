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
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSkewCoefficient(t *testing.T) {
	assert.Equal(t, 0.0, skewCoefficient(nil))
	assert.Equal(t, 0.0, skewCoefficient([]int64{100}))
	assert.Equal(t, 0.0, skewCoefficient([]int64{0, 0, 0}))
	assert.Equal(t, 0.0, skewCoefficient([]int64{10, 10, 10, 10}))
	// mean 50, sample stddev sqrt(((0-50)^2 + (100-50)^2) / 1) = 70.71
	assert.InDelta(t, 141.42, skewCoefficient([]int64{0, 100}), 0.01)
	assert.False(t, math.IsNaN(skewCoefficient([]int64{-1, 1})))
}

func TestBuildSkewTablesGroupsAndSorts(t *testing.T) {
	rows := []storageSkewRow{
		{OID: 1, Schema: "public", Table: "even", SegmentID: 0, RowCount: 10},
		{OID: 1, Schema: "public", Table: "even", SegmentID: 1, RowCount: 10},
		{OID: 2, Schema: "public", Table: "skewed", SegmentID: 0, RowCount: 0},
		{OID: 2, Schema: "public", Table: "skewed", SegmentID: 1, RowCount: 100},
	}
	tables := buildSkewTables("db1", rows)
	require.Len(t, tables, 2)
	assert.Equal(t, "skewed", tables[0].Table)
	assert.Equal(t, "db1", tables[0].Database)
	assert.Len(t, tables[0].Segments, 2)
	assert.Greater(t, tables[0].Coefficient, tables[1].Coefficient)

	mergeSkewSegmentSizes(tables, []storageSegmentSizeRow{{OID: 2, SegmentID: 1, SizeBytes: 4096}})
	assert.Equal(t, int64(0), tables[0].Segments[0].SizeBytes)
	assert.Equal(t, int64(4096), tables[0].Segments[1].SizeBytes)
}

func TestTopSkewPerDatabaseAndIndex(t *testing.T) {
	tables := []StorageSkew{
		{Database: "a", OID: 1, Coefficient: 90},
		{Database: "b", OID: 2, Coefficient: 80},
		{Database: "a", OID: 3, Coefficient: 70},
		{Database: "a", OID: 4, Coefficient: 60},
	}
	top := topSkewPerDatabase(tables, 2)
	require.Len(t, top, 3)
	assert.Equal(t, []uint32{1, 2, 3}, []uint32{top[0].OID, top[1].OID, top[2].OID})

	index := skewByDatabase(&SkewAnalysis{Tables: tables})
	assert.Equal(t, 70.0, index["a"][3])
	assert.Equal(t, 80.0, index["b"][2])
	assert.Empty(t, skewByDatabase(nil))
}
