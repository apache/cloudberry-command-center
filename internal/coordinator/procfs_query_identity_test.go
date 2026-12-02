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

package coordinator

import (
	pbc "github.com/apache/cloudberry-command-center/api/proto/common"
	"github.com/apache/cloudberry-command-center/internal/gp"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"testing"
)

func TestCoordinatorProcfsIdentity(t *testing.T) {
	for _, tc := range []struct {
		name    string
		segment int64
		pid     int64
		ccnt    int32
		state   string
		running bool
		want    int32
	}{
		{"simple query lag", -1, 42, 1, "SELECT", true, 2},
		{"already exact", -1, 42, 2, "SELECT", true, 2},
		{"older command", -1, 42, 0, "SELECT", true, 0},
		{"different backend", -1, 43, 1, "SELECT", true, 1},
		{"idle", -1, 42, 1, "idle", true, 1},
		{"unknown state", -1, 42, 1, "", true, 1},
		{"unknown command", -1, 42, -1, "SELECT", true, -1},
		{"executor", 0, 42, 1, "SELECT", true, 1},
		{"completed query", -1, 42, 1, "SELECT", false, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := gp.NewSessionsStorage(zap.NewNop().Sugar(), nil, nil)
			require.NoError(t, s.RefreshSessionList([]*gp.GpStatActivity{{SessID: 10, Pid: 42, Usename: "test"}}, true))
			info, ok := s.GetSession(gp.SessionKey{SessID: 10})
			require.True(t, ok)
			if tc.running {
				info.SessionData.RunningQueries.SetCurrentQuery(2, 0)
			}
			proc := &pbc.GpPidProcInfo{GpSegmentId: tc.segment, SessId: 10, Pid: tc.pid, Ccnt: tc.ccnt, State: tc.state}
			correlateCoordinatorProcfs([]*pbc.GpPidProcInfo{proc}, s, snapshotCoordinatorProcfsIdentity(s))
			require.Equal(t, tc.want, proc.Ccnt)
		})
	}
}

func TestCoordinatorProcfsIdentityChangesDuringCollection(t *testing.T) {
	for _, change := range []string{"next command", "completed", "backend changed", "started during collection"} {
		t.Run(change, func(t *testing.T) {
			s := gp.NewSessionsStorage(zap.NewNop().Sugar(), nil, nil)
			require.NoError(t, s.RefreshSessionList([]*gp.GpStatActivity{{SessID: 10, Pid: 42, Usename: "test"}}, true))
			info, ok := s.GetSession(gp.SessionKey{SessID: 10})
			require.True(t, ok)
			if change != "started during collection" {
				info.SessionData.RunningQueries.SetCurrentQuery(2, 0)
			}
			before := snapshotCoordinatorProcfsIdentity(s)
			proc := &pbc.GpPidProcInfo{GpSegmentId: -1, SessId: 10, Pid: 42, Ccnt: 2, State: "SELECT"}
			info.SessionLock.Lock()
			switch change {
			case "next command", "started during collection":
				info.SessionData.RunningQueries.SetCurrentQuery(3, 0)
			case "completed":
				info.SessionData.RunningQueries.Ccnts = nil
			case "backend changed":
				info.SessionData.GpStatInfo.Pid = 43
			}
			info.SessionLock.Unlock()
			correlateCoordinatorProcfs([]*pbc.GpPidProcInfo{proc}, s, before)
			require.Equal(t, int32(2), proc.Ccnt)
		})
	}
}
