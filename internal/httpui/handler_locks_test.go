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
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/timestamppb"

	pbc "github.com/apache/cloudberry-command-center/api/proto/common"
	"github.com/apache/cloudberry-command-center/internal/gp"
)

func lockTestSession(id, blockedBy int64, blockedFor time.Duration, now time.Time) *pbc.SessionState {
	si := &pbc.SessionInfo{
		Pid:             id + 100,
		User:            "ccdemo",
		Database:        "ccdemo",
		State:           "active",
		BlockedBySessId: blockedBy,
		WaitMode:        "AccessShareLock",
		LockedItem:      "17056",
		LockedMode:      "AccessExclusiveLock",
	}
	state := &pbc.SessionState{
		Hostname:         "cdw",
		SessionKey:       &pbc.SessionKey{SessId: id, TmId: 99},
		SessionInfo:      si,
		RunningQuery:     &pbc.QueryKey{Ssid: int32(id), Ccnt: 1},
		RunningQueryInfo: &pbc.QueryInfo{QueryText: "select * from lock_demo"},
	}
	if blockedBy > 0 {
		si.State = "blocked"
		// The statement ran for an hour before it had to wait.
		si.StateChange = timestamppb.New(now.Add(-blockedFor - time.Hour))
		si.QueryStart = si.StateChange
		si.WaitStart = timestamppb.New(now.Add(-blockedFor))
	}
	return state
}

func TestBuildLockTreeChainsAndSorting(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	states := []*pbc.SessionState{
		lockTestSession(1, 0, 0, now),
		lockTestSession(2, 1, 10*time.Second, now),
		lockTestSession(3, 2, 30*time.Second, now),
		lockTestSession(4, 1, 5*time.Second, now),
		lockTestSession(99, 0, 0, now), // unrelated session, must be omitted
	}

	tree, blocked := buildLockTree(states, now)
	require.Len(t, tree, 1)
	assert.Equal(t, int64(1), tree[0].SessionID)
	assert.Equal(t, 3, blocked)
	assert.False(t, tree[0].Blocked)
	assert.Equal(t, 0, tree[0].BlockedLevel)

	require.Len(t, tree[0].Children, 2)
	// Children are ordered by wait time (longest first), then session ID.
	assert.Equal(t, int64(2), tree[0].Children[0].SessionID)
	assert.Equal(t, int64(4), tree[0].Children[1].SessionID)
	assert.Equal(t, 1, tree[0].Children[0].BlockedLevel)
	assert.InDelta(t, 10.0, tree[0].Children[0].WaitSeconds, 0.01)
	assert.Equal(t, "AccessShareLock", tree[0].Children[0].WaitMode)
	assert.Equal(t, "17056", tree[0].Children[0].LockedItem)
	assert.Equal(t, "select * from lock_demo", tree[0].Children[0].QueryText)
	require.NotNil(t, tree[0].Children[0].QueryKey)
	assert.Equal(t, int32(2), tree[0].Children[0].QueryKey.Ssid)

	require.Len(t, tree[0].Children[0].Children, 1)
	assert.Equal(t, int64(3), tree[0].Children[0].Children[0].SessionID)
	assert.Equal(t, 2, tree[0].Children[0].Children[0].BlockedLevel)
	assert.InDelta(t, 30.0, tree[0].Children[0].Children[0].WaitSeconds, 0.01)
}

func TestBuildLockTreeMissingBlockerAndCycle(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	states := []*pbc.SessionState{
		lockTestSession(10, 999, time.Second, now),  // missing blocker
		lockTestSession(20, 30, 2*time.Second, now), // two-node cycle
		lockTestSession(30, 20, 3*time.Second, now),
		lockTestSession(40, 20, 4*time.Second, now),
	}

	tree, blocked := buildLockTree(states, now)
	assert.Equal(t, 4, blocked)
	assert.NotEmpty(t, tree)

	seen := map[int64]int{}
	var walk func(nodes []*LockTreeNode)
	walk = func(nodes []*LockTreeNode) {
		for _, node := range nodes {
			seen[node.SessionID]++
			walk(node.Children)
		}
	}
	walk(tree)
	assert.Equal(t, map[int64]int{10: 1, 20: 1, 30: 1, 40: 1}, seen)
}

func TestResolveLockedItemNames(t *testing.T) {
	tree := []*LockTreeNode{
		{
			Database:   "ccdemo",
			LockedItem: "17056",
			Children: []*LockTreeNode{
				{Database: "other", LockedItem: "public.already_named", Children: []*LockTreeNode{}},
			},
		},
	}
	locks := []gp.LockDetail{
		{Database: "ccdemo", RelationOID: "17056", Schema: "public", Relation: "lock_demo"},
	}

	resolveLockedItemNames(tree, locks)
	assert.Equal(t, "public.lock_demo", tree[0].LockedItem)
	assert.Equal(t, "public.already_named", tree[0].Children[0].LockedItem)
}

func TestResolveLockedItemNamesFallsBackToSharedLocks(t *testing.T) {
	tree := []*LockTreeNode{{Database: "ccdemo", LockedItem: "1262", Children: []*LockTreeNode{}}}
	locks := []gp.LockDetail{
		{Database: "", RelationOID: "1262", Schema: "pg_catalog", Relation: "pg_database"},
	}

	resolveLockedItemNames(tree, locks)
	assert.Equal(t, "pg_catalog.pg_database", tree[0].LockedItem)
}

func TestGetLocksRequiresBackend(t *testing.T) {
	s, mux := newTestMux()
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/locks", nil))

	assert.Equal(t, http.StatusServiceUnavailable, rr.Code)
	assert.NotNil(t, s)
}

func TestCapLockRows(t *testing.T) {
	locks := []gp.LockDetail{
		{SessionID: 1, Granted: true},
		{SessionID: 2, Granted: false},
		{SessionID: 3, Granted: true},
		{SessionID: 4, Granted: false},
	}

	rows, truncated := capLockRows(locks, 10)
	assert.False(t, truncated)
	assert.Len(t, rows, 4)

	rows, truncated = capLockRows(locks, 3)
	assert.True(t, truncated)
	ids := make([]int, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, int(row.SessionID))
	}
	assert.Equal(t, []int{2, 4, 1}, ids, "waiting locks come first")
}
