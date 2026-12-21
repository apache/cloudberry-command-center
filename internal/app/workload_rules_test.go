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

package app

import (
	"context"
	"errors"
	"testing"
	"time"

	pbm "github.com/apache/cloudberry-command-center/api/proto/agent_coordinator"
	pbc "github.com/apache/cloudberry-command-center/api/proto/common"
)

type fakeWorkloadGRPC struct{}

func (fakeWorkloadGRPC) GetGPQueries(context.Context, *pbm.GetGPQueriesReq) (*pbm.GetGPSessionsResponse, error) {
	return &pbm.GetGPSessionsResponse{SessionsState: []*pbc.SessionState{
		{SessionKey: &pbc.SessionKey{SessId: 1}, SessionInfo: &pbc.SessionInfo{User: "gpadmin", ApplicationName: "psql", State: "idle"}},
		{SessionKey: &pbc.SessionKey{SessId: 2}, SessionInfo: &pbc.SessionInfo{User: "alice", ApplicationName: "cloudberry-command-center-sql-editor", State: "idle"}},
	}}, nil
}

type staticSuperusers struct {
	names map[string]bool
	err   error
}

func (s staticSuperusers) Superusers(context.Context) (map[string]bool, error) {
	return s.names, s.err
}

func TestGatherWorkloadRuleSnapshotFlagsSuperusersAndAppName(t *testing.T) {
	snapshot, err := gatherWorkloadRuleSnapshot(context.Background(), fakeWorkloadGRPC{},
		staticSuperusers{names: map[string]bool{"gpadmin": true}})
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Sessions) != 2 {
		t.Fatalf("sessions = %+v", snapshot.Sessions)
	}
	if !snapshot.Sessions[0].Superuser || snapshot.Sessions[1].Superuser {
		t.Fatalf("superuser flags wrong: %+v", snapshot.Sessions)
	}
	if snapshot.Sessions[1].ApplicationName != "cloudberry-command-center-sql-editor" {
		t.Fatalf("application name not copied: %+v", snapshot.Sessions[1])
	}

	if _, err := gatherWorkloadRuleSnapshot(context.Background(), fakeWorkloadGRPC{},
		staticSuperusers{err: errors.New("db down")}); err == nil {
		t.Fatal("unknown superusers must fail the cycle instead of acting blindly")
	}
}

func TestSuperuserCacheKeepsLastKnownSet(t *testing.T) {
	calls := 0
	fail := false
	cache := newSuperuserCache(time.Nanosecond, func(context.Context) (map[string]bool, error) {
		calls++
		if fail {
			return nil, errors.New("db down")
		}
		return map[string]bool{"gpadmin": true}, nil
	})
	names, err := cache.Superusers(context.Background())
	if err != nil || !names["gpadmin"] {
		t.Fatalf("first fetch: %v %v", names, err)
	}
	fail = true
	time.Sleep(time.Millisecond)
	names, err = cache.Superusers(context.Background())
	if err != nil || !names["gpadmin"] || calls != 2 {
		t.Fatalf("refresh failure should keep the last set: %v %v calls=%d", names, err, calls)
	}

	empty := newSuperuserCache(time.Minute, func(context.Context) (map[string]bool, error) {
		return nil, errors.New("db down")
	})
	if _, err := empty.Superusers(context.Background()); err == nil {
		t.Fatal("no known set and a failed fetch must return an error")
	}
}
