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

package grpc

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"google.golang.org/protobuf/types/known/timestamppb"

	pbm "github.com/apache/cloudberry-command-center/api/proto/agent_coordinator"
	pbc "github.com/apache/cloudberry-command-center/api/proto/common"
	"github.com/apache/cloudberry-command-center/internal/coordinator"
	"github.com/apache/cloudberry-command-center/internal/gp"
	"github.com/apache/cloudberry-command-center/internal/gp/stat_activity"
	"github.com/apache/cloudberry-command-center/internal/storage"
)

func TestMatchesRunningFilter(t *testing.T) {
	now := time.Now()
	queued := 3.0
	spill := func(bytes int64) *pbc.GPMetrics { return &pbc.GPMetrics{Spill: &pbc.SpillInfo{TotalBytes: bytes}} }
	const (
		runningActivity = pbm.QueryActivity_QUERY_ACTIVITY_RUNNING
		queuedActivity  = pbm.QueryActivity_QUERY_ACTIVITY_QUEUED
		blockedActivity = pbm.QueryActivity_QUERY_ACTIVITY_BLOCKED
	)
	for _, tc := range []struct {
		name   string
		filter *pbm.RunningQueryFilter
		state  *pbc.SessionState
		want   bool
	}{
		{"no filter", nil, &pbc.SessionState{}, true},
		{"empty filter", &pbm.RunningQueryFilter{}, &pbc.SessionState{}, true},
		{"running", &pbm.RunningQueryFilter{Activity: runningActivity}, &pbc.SessionState{SessionInfo: &pbc.SessionInfo{}}, true},
		{"queued is not running", &pbm.RunningQueryFilter{Activity: runningActivity}, &pbc.SessionState{SessionInfo: &pbc.SessionInfo{QueuedSeconds: &queued}}, false},
		{"queued", &pbm.RunningQueryFilter{Activity: queuedActivity}, &pbc.SessionState{SessionInfo: &pbc.SessionInfo{QueuedSeconds: &queued}}, true},
		{"blocked", &pbm.RunningQueryFilter{Activity: blockedActivity}, &pbc.SessionState{SessionInfo: &pbc.SessionInfo{BlockedBySessId: 9}}, true},
		{"not blocked", &pbm.RunningQueryFilter{Activity: blockedActivity}, &pbc.SessionState{SessionInfo: &pbc.SessionInfo{}}, false},
		{"long enough", &pbm.RunningQueryFilter{MinDurationSeconds: 60}, &pbc.SessionState{SessionInfo: &pbc.SessionInfo{QueryStart: timestamppb.New(now.Add(-time.Minute))}}, true},
		{"too short", &pbm.RunningQueryFilter{MinDurationSeconds: 60}, &pbc.SessionState{SessionInfo: &pbc.SessionInfo{QueryStart: timestamppb.New(now.Add(-59 * time.Second))}}, false},
		{"submit time without a session", &pbm.RunningQueryFilter{MinDurationSeconds: 60}, &pbc.SessionState{RunningQueryInfo: &pbc.QueryInfo{SubmitTime: timestamppb.New(now.Add(-time.Hour))}}, true},
		{"unknown start", &pbm.RunningQueryFilter{MinDurationSeconds: 60}, &pbc.SessionState{}, false},
		{"session spills now", &pbm.RunningQueryFilter{MinSpillBytes: 100}, &pbc.SessionState{LastMetrics: spill(100)}, true},
		{"collector reported spill", &pbm.RunningQueryFilter{MinSpillBytes: 100}, &pbc.SessionState{LastMetrics: spill(0), QueryMetrics: spill(200)}, true},
		{"too little spill", &pbm.RunningQueryFilter{MinSpillBytes: 100}, &pbc.SessionState{LastMetrics: spill(99)}, false},
		{"all conditions must hold", &pbm.RunningQueryFilter{Activity: queuedActivity, MinSpillBytes: 100}, &pbc.SessionState{LastMetrics: spill(100)}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, matchesRunningFilter(tc.filter, tc.state, now))
		})
	}
}

type fakeActivityLister struct{ sessions []*gp.GpStatActivity }

func (f *fakeActivityLister) Start(context.Context) error { return nil }
func (f *fakeActivityLister) Stop()                       {}
func (f *fakeActivityLister) List(context.Context) ([]*gp.GpStatActivity, error) {
	return f.sessions, nil
}
func (f *fakeActivityLister) ListAllSessions(context.Context) ([]stat_activity.SessionPid, error) {
	return nil, nil
}

func TestGetGPQueriesFiltersBeforePagination(t *testing.T) {
	logger := zap.NewNop().Sugar()
	rq := storage.NewRunningQueriesStorage()
	lister := &fakeActivityLister{}
	queued := 5.0
	for ssid := 1; ssid <= 20; ssid++ {
		session := &gp.GpStatActivity{SessID: ssid, Usename: "alice"}
		if ssid%4 == 0 {
			session.QueuedSeconds = &queued
		}
		lister.sessions = append(lister.sessions, session)
		_, err := rq.StoreInfoInStorage(
			storage.NewQueryKey(&pbc.QueryKey{Ssid: int32(ssid), Ccnt: 1}, &pbc.SegmentKey{Dbid: 1, Segindex: -1}, storage.UnsetSliceId),
			int32(pbc.QueryStatus_QUERY_STATUS_START), storage.MeasuredQueryTimes{}, &pbc.QueryInfo{},
			&pbc.AdditionalQueryInfo{SliceId: storage.UnsetSliceId}, &pbc.GPMetrics{})
		require.NoError(t, err)
	}
	bg := coordinator.NewBackgroundStorage(logger, gp.NewSessionsStorage(logger, rq, nil), rq, storage.NewAggregatedStorage(logger), nil, lister, nil)
	server := NewGetCoordinatorInfoServer("test", logger, 0, bg, time.Minute, false)

	var seen []int32
	token, sizes := "", []int{}
	for {
		resp, err := server.GetGPQueries(context.Background(), &pbm.GetGPQueriesReq{
			RunningOnly:   true,
			RunningFilter: &pbm.RunningQueryFilter{Activity: pbm.QueryActivity_QUERY_ACTIVITY_QUEUED},
			PageSize:      2,
			PageToken:     token,
		})
		require.NoError(t, err)
		sizes = append(sizes, len(resp.SessionsState))
		for _, state := range resp.SessionsState {
			seen = append(seen, state.RunningQuery.Ssid)
		}
		if token = resp.NextPageToken; token == "" {
			break
		}
	}
	assert.Equal(t, []int{2, 2, 1}, sizes, "pages stay full")
	assert.Equal(t, []int32{4, 8, 12, 16, 20}, seen, "the order is fixed even without a sort field")
}
