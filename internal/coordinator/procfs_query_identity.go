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
	"strings"

	pbm "github.com/apache/cloudberry-command-center/api/proto/agent_coordinator"
	pbc "github.com/apache/cloudberry-command-center/api/proto/common"
	"github.com/apache/cloudberry-command-center/internal/gp"
)

// Keep the session object as well as PID/command identity: a replaced session
// must not inherit a sample collected for an earlier backend.
type coordinatorProcfsIdentity struct {
	session *gp.SessionInfo
	pid     int64
	ccnt    int32
}

func snapshotCoordinatorProcfsIdentity(sessions *gp.SessionsStorage) map[gp.SessionKey]coordinatorProcfsIdentity {
	snapshot := make(map[gp.SessionKey]coordinatorProcfsIdentity)
	if sessions == nil {
		return snapshot
	}
	for key, info := range sessions.GetSessions() {
		info.SessionLock.RLock()
		activity := info.SessionData.GpStatInfo
		ccnt := gp.GetRunningCcnt(&info.SessionData, pbm.RunningQueryType_RQT_TOP)
		if activity != nil && len(info.SessionData.RunningQueries.Ccnts) > 0 && ccnt > 0 {
			snapshot[key] = coordinatorProcfsIdentity{session: info, pid: int64(activity.Pid), ccnt: ccnt}
		}
		info.SessionLock.RUnlock()
	}
	return snapshot
}

// A simple-protocol QD title can precede CreateQueryDesc's command increment.
// Correct only that one-step lag when collector state identifies a running
// query on the same backend before and after collection. Never change QE,
// idle, unknown, unrelated or concurrently changed rows.
func correlateCoordinatorProcfs(procs []*pbc.GpPidProcInfo, sessions *gp.SessionsStorage, before map[gp.SessionKey]coordinatorProcfsIdentity) {
	if sessions == nil {
		return
	}
	for _, proc := range procs {
		if proc == nil || proc.GpSegmentId != -1 || proc.Ccnt < 0 || proc.State == "" || strings.HasPrefix(strings.ToLower(proc.State), "idle") {
			continue
		}
		key := gp.SessionKey{SessID: int(proc.SessId)}
		previous, captured := before[key]
		if !captured {
			continue
		}
		info, ok := sessions.GetSession(key)
		if !ok {
			continue
		}
		info.SessionLock.RLock()
		activity := info.SessionData.GpStatInfo
		ccnt := gp.GetRunningCcnt(&info.SessionData, pbm.RunningQueryType_RQT_TOP)
		if previous.session == info && previous.pid == proc.Pid && previous.ccnt == ccnt && activity != nil && int64(activity.Pid) == proc.Pid && len(info.SessionData.RunningQueries.Ccnts) > 0 && ccnt > 0 && proc.Ccnt == ccnt-1 {
			proc.Ccnt = ccnt
		}
		info.SessionLock.RUnlock()
	}
}
