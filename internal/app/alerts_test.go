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
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	pbm "github.com/apache/cloudberry-command-center/api/proto/agent_coordinator"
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

type fakeAlertGRPC struct {
	frame       *storage.MetricsTrendFrame
	frameCalled int
}

func (f *fakeAlertGRPC) GetGPQueries(context.Context, *pbm.GetGPQueriesReq) (*pbm.GetGPSessionsResponse, error) {
	return &pbm.GetGPSessionsResponse{}, nil
}

func (f *fakeAlertGRPC) GetLatestMetricsFrame() (*storage.MetricsTrendFrame, error) {
	f.frameCalled++
	return f.frame, nil
}

func TestGatherAlertSnapshotUsesLatestFrame(t *testing.T) {
	gib := uint64(1 << 30)
	server := &fakeAlertGRPC{frame: &storage.MetricsTrendFrame{Hosts: []storage.HostMetricPoint{{
		HostName: "sdw1", CPUUsage: 0.5, MemoryTotalBytes: 8 * gib, MemoryAvailableBytes: 2 * gib,
	}}}}
	snapshot, err := gatherAlertSnapshot(context.Background(), server)
	if err != nil {
		t.Fatal(err)
	}
	if server.frameCalled != 1 {
		t.Fatalf("GetLatestMetricsFrame calls = %d, want 1", server.frameCalled)
	}
	if len(snapshot.Hosts) != 1 || snapshot.Hosts[0].CPUPercent != 50 || snapshot.Hosts[0].MemoryPercent != 75 {
		t.Fatalf("unexpected host samples: %+v", snapshot.Hosts)
	}

	server.frame = nil
	snapshot, err = gatherAlertSnapshot(context.Background(), server)
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Hosts) != 0 || snapshot.RuleSuppressed("host_cpu_high") {
		t.Fatalf("empty ring should give no hosts and no data error: %+v", snapshot)
	}
}
