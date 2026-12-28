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

package stat_activity

import (
	"strings"
	"testing"
)

// unit tests never run the SQL, so pin the predicates here
func TestLocksQuery_Shape(t *testing.T) {
	sql := strings.Join(strings.Fields(locksQuery), " ")

	for _, tc := range []struct {
		predicate string
		want      int
	}{
		{"l.gp_segment_id = w.gp_segment_id", 2},
		{"l.mppsessionid <> w.mppsessionid", 2},
		{"l.transactionid = w.transactionid", 1},
		{"l.transactionid is not NULL", 1},
		{"UNION ALL", 1},
	} {
		if got := strings.Count(sql, tc.predicate); got != tc.want {
			t.Errorf("locksQuery must contain %q %d time(s), found %d", tc.predicate, tc.want, got)
		}
	}
}

func TestCloudberrySessionsQuery_QueueTime(t *testing.T) {
	sql := strings.Join(strings.Fields(cloudberrySessionsQuery), " ")

	// Both columns must use the waits that WaitingReason reports as
	// resgroup or resqueue, and stay NULL (no ELSE) otherwise.
	const queued = "CASE WHEN wait_event_type IN ('ResourceGroup', 'ResourceQueue') " +
		"OR (wait_event_type = 'Lock' AND wait_event = 'resource queue') THEN "
	for _, want := range []string{
		queued + "CAST(clock_timestamp() - query_start AS text) END AS rsgqueueduration,",
		queued + "CAST(extract(epoch from clock_timestamp() - query_start) AS double precision) END AS QueuedSeconds,",
	} {
		if !strings.Contains(sql, want) {
			t.Errorf("cloudberrySessionsQuery must contain %q", want)
		}
	}
}

func TestGP6SessionsQuery_QueueTime(t *testing.T) {
	sql := strings.Join(strings.Fields(gp6SessionsQuery), " ")
	want := "rsgqueueduration, -- NULL unless the session waits for a resource group now. " +
		"CASE WHEN waiting_reason = 'resgroup' " +
		"THEN CAST(extract(epoch from rsgqueueduration) AS double precision) END AS QueuedSeconds,"
	if !strings.Contains(sql, want) {
		t.Errorf("gp6SessionsQuery must contain %q", want)
	}
}

func TestLeftJoinKeepsQueueTime(t *testing.T) {
	seconds, text := 0.0, "00:00:00"
	activity := (&Lister{}).leftJoin([]Session{
		{SessID: 1, QueuedSeconds: &seconds, Rsgqueueduration: &text},
		{SessID: 2},
	}, nil)
	if got := activity[0]; got.QueuedSeconds == nil || *got.QueuedSeconds != 0 || *got.Rsgqueueduration != text {
		t.Errorf("queue time lost: %+v", got)
	}
	if got := activity[1]; got.QueuedSeconds != nil || got.Rsgqueueduration != nil {
		t.Errorf("a session that is not queued must have no queue time: %+v", got)
	}
}
