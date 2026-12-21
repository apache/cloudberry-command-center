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
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseDatabaseInfoCloudberry(t *testing.T) {
	raw := "PostgreSQL 14.10 (Apache Cloudberry 2.2.0-incubating build 13d3c58eaa0) on x86_64-pc-linux-gnu, compiled by gcc (GCC) 11.5.0 20240719 (Red Hat 11.5.0-14), 64-bit compiled on Nov  3 2026 07:36:44"
	info := ParseDatabaseInfo(raw)

	assert.Equal(t, "Apache Cloudberry", info.System)
	assert.Equal(t, "2.2.0-incubating", info.Version)
	assert.Equal(t, "14.10", info.PostgresVersion)
	assert.Equal(t, "13d3c58eaa0", info.Build)
	assert.Equal(t, "x86_64-pc-linux-gnu", info.Platform)
	assert.Equal(t, raw, info.Raw)
}

func TestParseDatabaseInfoFallback(t *testing.T) {
	info := ParseDatabaseInfo("PostgreSQL 16.1")
	assert.Equal(t, "PostgreSQL", info.System)
	assert.Equal(t, "16.1", info.Version)
	assert.Empty(t, info.PostgresVersion)
}
