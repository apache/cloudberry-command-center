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

package queryhistory

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/apache/cloudberry-command-center/internal/config"
)

func TestNewService(t *testing.T) {
	cfg, err := config.DefaultConfig()
	require.NoError(t, err)
	assert.Nil(t, NewService(cfg))

	cfg.Writers.Targets = append(cfg.Writers.Targets, config.WriterTarget{
		Type:     "clickhouse",
		Enabled:  true,
		Addrs:    []string{"clickhouse:9000"},
		Database: "cloudberry_command_center",
	})
	service := NewService(cfg)
	require.NotNil(t, service)
	assert.Equal(t, "clickhouse:9000", service.cfg.Addrs[0])
}

func TestBuildWhereIncludesFilters(t *testing.T) {
	min := 1.5
	max := 60.0
	p := SearchParams{
		From:               time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC),
		To:                 time.Date(2026, 12, 17, 6, 0, 0, 0, time.UTC),
		User:               "ccdemo",
		Database:           "ccdemo",
		Status:             "QUERY_STATUS_DONE",
		StatKind:           "SK_PRECISE",
		QueryText:          "pg_sleep",
		MinDurationSeconds: &min,
		MaxDurationSeconds: &max,
	}
	where, args := buildWhere(p)
	assert.Contains(t, where, "start_time")
	assert.Contains(t, where, "positionCaseInsensitive(user_name")
	assert.Contains(t, where, "positionCaseInsensitive(database_name")
	assert.Contains(t, where, "ifNull(query_status, '') = ?")
	assert.Contains(t, where, "ifNull(stat_kind, '') = ?")
	assert.Contains(t, where, "positionCaseInsensitive(ifNull(query_text")
	assert.Len(t, args, 9)

	where, args = buildWhere(SearchParams{})
	assert.Contains(t, where, "user_name NOT IN")
	assert.Empty(t, args)

	where, _ = buildWhere(SearchParams{ShowSystem: true})
	assert.Empty(t, where)
}

func TestNormalizeSearchParams(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

	p := normalizeSearchParams(SearchParams{PageSize: 1000}, now)
	assert.Equal(t, 1, p.Page)
	assert.Equal(t, maxPageSize, p.PageSize)
	assert.Equal(t, now.Add(-defaultSearchWindow), p.From)
	assert.True(t, p.To.IsZero())

	to := now.Add(-time.Hour)
	p = normalizeSearchParams(SearchParams{To: to}, now)
	assert.True(t, p.From.IsZero(), "an explicit bound turns off the default window")
	assert.Equal(t, to, p.To)
	assert.Equal(t, defaultPageSize, p.PageSize)
}
