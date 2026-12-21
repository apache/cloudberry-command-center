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

package httpui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/apache/cloudberry-command-center/internal/gp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setGPCacheForTest(t *testing.T, key string, value interface{}) {
	t.Helper()
	old, hadOld := gp.GetCachedItem(key)
	t.Cleanup(func() {
		if hadOld {
			gp.SetCachedItem(key, old)
		} else {
			gp.DeleteCachedItem(key)
		}
	})
	gp.SetCachedItem(key, &gp.CacheItem{
		ItemValue:   value,
		Status:      gp.CacheOk,
		RefreshDate: time.Now(),
	})
}

func TestClusterXIDAgeEndpoint(t *testing.T) {
	report := &gp.XIDAgeReport{
		GeneratedAt:          time.Unix(1700000000, 0),
		WraparoundLimit:      gp.XIDWraparoundLimit,
		MaxXIDAge:            780,
		MaxWraparoundPercent: 0.00004,
		Databases: []gp.XIDAgeDatabase{{
			Database:      "postgres",
			XIDAge:        780,
			MXIDAge:       12,
			WraparoundPct: 0.00004,
			RemainingTxns: gp.XIDWraparoundLimit - 780,
		}},
	}
	setGPCacheForTest(t, gp.XIDAgeConfig, report)
	s := newTestServer()
	rec := httptest.NewRecorder()

	s.handleGetClusterXIDAge(rec, httptest.NewRequest(http.MethodGet, "/api/cluster/xid-age", nil))

	require.Equal(t, http.StatusOK, rec.Code)
	var got gp.XIDAgeReport
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
	assert.Equal(t, gp.XIDWraparoundLimit, got.WraparoundLimit)
	assert.Equal(t, int64(780), got.MaxXIDAge)
	require.Len(t, got.Databases, 1)
	assert.Equal(t, "postgres", got.Databases[0].Database)
	assert.Equal(t, gp.XIDWraparoundLimit-780, got.Databases[0].RemainingTxns)
}

func TestClusterReplicationEndpoint(t *testing.T) {
	writeLag := 0.25
	replayLag := 1.5
	report := &gp.ReplicationReport{
		GeneratedAt: time.Unix(1700000000, 0),
		Summary: gp.ReplicationSummary{
			Streams: 2, Streaming: 2, Synchronized: 1, NotSynchronized: 1,
			MaxReplayLagSeconds: replayLag,
		},
		Streams: []gp.ReplicationStream{{
			Content: 3, PrimaryHost: "sdw04", MirrorHost: "sdw05",
			State: "streaming", SyncState: "async", SyncError: "",
			WriteLagSeconds: &writeLag, ReplayLagSeconds: &replayLag,
			SentLSN: "0/ABC", ReplayLSN: "0/ABC",
		}},
	}
	setGPCacheForTest(t, gp.ReplicationConfig, report)
	s := newTestServer()
	rec := httptest.NewRecorder()

	s.handleGetClusterReplication(rec, httptest.NewRequest(http.MethodGet, "/api/cluster/replication", nil))

	require.Equal(t, http.StatusOK, rec.Code)
	var got gp.ReplicationReport
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
	assert.Equal(t, 2, got.Summary.Streams)
	assert.Equal(t, 1, got.Summary.NotSynchronized)
	require.Len(t, got.Streams, 1)
	require.NotNil(t, got.Streams[0].ReplayLagSeconds)
	assert.Equal(t, replayLag, *got.Streams[0].ReplayLagSeconds)
	assert.Equal(t, "sdw04", got.Streams[0].PrimaryHost)
}

func TestClusterVacuumProgressWorksWithoutRecommendationService(t *testing.T) {
	report := &gp.VacuumProgressReport{
		GeneratedAt:       time.Unix(1700000000, 0),
		InProgress:        1,
		AutovacuumWorkers: 2,
		Progress: []gp.VacuumProgressItem{{
			SegmentID: 4, PID: 1234, Database: "postgres", Relation: "public.t",
			Phase: "scanning heap", HeapBlocksTotal: 100, HeapBlocksScanned: 40,
		}},
	}
	setGPCacheForTest(t, gp.VacuumProgressConfig, report)
	s := newTestServer()
	rec := httptest.NewRecorder()

	s.handleGetClusterVacuum(rec, httptest.NewRequest(http.MethodGet, "/api/cluster/vacuum", nil))

	require.Equal(t, http.StatusOK, rec.Code)
	var got clusterVacuumResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
	assert.Equal(t, 1, got.InProgress)
	assert.Equal(t, 2, got.AutovacuumWorkers)
	require.Len(t, got.Progress, 1)
	assert.Equal(t, "public.t", got.Progress[0].Relation)
	assert.Equal(t, 0, got.BacklogTotal)
	assert.NotEmpty(t, got.BacklogError)
}
