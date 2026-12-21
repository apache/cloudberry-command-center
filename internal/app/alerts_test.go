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
	"github.com/apache/cloudberry-command-center/internal/alerts"
	"github.com/apache/cloudberry-command-center/internal/config"
	"github.com/apache/cloudberry-command-center/internal/storage"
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

func TestHostAlertSampleUsesPercentAndMemAvailable(t *testing.T) {
	gib := uint64(1 << 30)
	sample := hostAlertSample(storage.HostMetricPoint{
		HostName:             "sdw1",
		CPUUsage:             0.95,
		MemoryUsage:          int64(3 * 64 * gib), // summed RSS far above RAM
		MemoryTotalBytes:     64 * gib,
		MemoryAvailableBytes: 4 * gib,
	})
	if sample.CPUPercent < 94.99 || sample.CPUPercent > 95.01 {
		t.Fatalf("CPUPercent = %v, want 95", sample.CPUPercent)
	}
	if sample.MemoryPercent != 93.75 {
		t.Fatalf("MemoryPercent = %v, want 93.75 from MemTotal-MemAvailable", sample.MemoryPercent)
	}

	cfg := config.DefaultAlertsConfig()
	findings := alerts.EvaluateSnapshot(alerts.Snapshot{Hosts: []alerts.HostSample{sample}}, cfg)
	rules := map[string]bool{}
	for _, finding := range findings {
		rules[finding.RuleID] = true
	}
	if !rules["host_cpu_high"] || !rules["host_memory_high"] {
		t.Fatalf("expected CPU and memory findings at default thresholds, got %+v", findings)
	}
}

func TestHostAlertSampleIgnoresRSSWithoutMemAvailable(t *testing.T) {
	sample := hostAlertSample(storage.HostMetricPoint{
		HostName:         "old-agent",
		CPUUsage:         0.1,
		MemoryUsage:      1 << 40,
		MemoryTotalBytes: 1 << 30,
	})
	if sample.MemoryPercent != 0 {
		t.Fatalf("MemoryPercent = %v, want 0 when MemAvailable is not reported", sample.MemoryPercent)
	}
}
