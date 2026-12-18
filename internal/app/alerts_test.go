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
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	pbc "github.com/apache/cloudberry-command-center/api/proto/common"
)

func TestQueryDurationFallsBackFromZeroQueryStart(t *testing.T) {
	now := time.Unix(1700000000, 0)
	session := &pbc.SessionState{
		SessionInfo:      &pbc.SessionInfo{QueryStart: &timestamppb.Timestamp{}},
		RunningQueryInfo: &pbc.QueryInfo{SubmitTime: timestamppb.New(now.Add(-10 * time.Second))},
	}
	if got := queryDurationSeconds(session, now); got != 10 {
		t.Fatalf("queryDurationSeconds = %v, want 10", got)
	}
}
