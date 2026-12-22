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
	"time"

	pbm "github.com/apache/cloudberry-command-center/api/proto/agent_coordinator"
	pbc "github.com/apache/cloudberry-command-center/api/proto/common"
)

// RunningQueryStart returns when a running query started: the session's
// query_start, or the submit time the collector reported when the session is
// not known. The result is zero when neither is known.
func RunningQueryStart(state *pbc.SessionState) time.Time {
	if start := state.GetSessionInfo().GetQueryStart(); start.GetSeconds() > 0 {
		return start.AsTime()
	}
	if submit := state.GetRunningQueryInfo().GetSubmitTime(); submit.GetSeconds() > 0 {
		return submit.AsTime()
	}
	return time.Time{}
}

// RunningQuerySpillBytes returns the spill size of a running query. While it
// runs the size comes from the work files of its session; the collector
// reports its own number only when the query is done.
func RunningQuerySpillBytes(state *pbc.SessionState) uint64 {
	return uint64(max(state.GetLastMetrics().GetSpill().GetTotalBytes(),
		state.GetQueryMetrics().GetSpill().GetTotalBytes(), 0))
}

func runningQueryActivity(state *pbc.SessionState) pbm.QueryActivity {
	info := state.GetSessionInfo()
	switch {
	case info != nil && info.QueuedSeconds != nil:
		return pbm.QueryActivity_QUERY_ACTIVITY_QUEUED
	case info.GetBlockedBySessId() != 0:
		return pbm.QueryActivity_QUERY_ACTIVITY_BLOCKED
	default:
		return pbm.QueryActivity_QUERY_ACTIVITY_RUNNING
	}
}

func matchesRunningFilter(filter *pbm.RunningQueryFilter, state *pbc.SessionState, now time.Time) bool {
	if filter == nil {
		return true
	}
	if activity := filter.GetActivity(); activity != pbm.QueryActivity_QUERY_ACTIVITY_UNSPECIFIED &&
		activity != runningQueryActivity(state) {
		return false
	}
	if filter.GetMinDurationSeconds() > 0 {
		start := RunningQueryStart(state)
		if start.IsZero() || now.Sub(start).Seconds() < filter.GetMinDurationSeconds() {
			return false
		}
	}
	return RunningQuerySpillBytes(state) >= filter.GetMinSpillBytes()
}
