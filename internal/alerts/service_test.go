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

package alerts

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/apache/cloudberry-command-center/internal/config"
)

func testAlertsConfig(t *testing.T) config.AlertsConfig {
	cfg := config.DefaultAlertsConfig()
	for _, rule := range []*config.AlertRuleConfig{
		&cfg.SegmentDown, &cfg.MirrorNotInSync, &cfg.ClusterUnbalanced,
		&cfg.QueryLongRunning, &cfg.QuerySpillLarge, &cfg.BlockedSession,
		&cfg.HostCPUHigh, &cfg.HostMemoryHigh,
	} {
		rule.Enabled = false
	}
	cfg.Enabled = true
	cfg.EvaluationInterval = time.Second
	cfg.HistoryLimit = 10
	cfg.StateFile = filepath.Join(t.TempDir(), "alerts_state.json")
	return cfg
}

func TestAlertLifecycleAndPersistence(t *testing.T) {
	cfg := testAlertsConfig(t)
	cfg.SegmentDown.Enabled = true
	service := NewService(cfg, zap.NewNop().Sugar())
	base := time.Unix(1700000000, 0)
	down := Snapshot{Time: base, Segments: []SegmentSample{{DBID: 2, Content: 0, Role: "p", Status: "d", Mode: "s", Hostname: "sdw1"}}}
	if err := service.Evaluate(down); err != nil {
		t.Fatal(err)
	}
	view := service.Snapshot()
	if len(view.Active) != 1 || view.Active[0].RuleID != "segment_down" {
		t.Fatalf("expected one segment_down active alert, got %+v", view.Active)
	}
	id := view.Active[0].ID
	if err := service.Evaluate(down); err != nil {
		t.Fatal(err)
	}
	view = service.Snapshot()
	if len(view.Active) != 1 || view.Active[0].ID != id {
		t.Fatalf("same finding should reuse alert id, got %+v", view.Active)
	}
	if _, err := service.Acknowledge(id, "alice"); err != nil {
		t.Fatal(err)
	}
	view = service.Snapshot()
	if view.Active[0].AcknowledgedBy != "alice" || view.Active[0].AcknowledgedAt == nil {
		t.Fatalf("ack was not recorded: %+v", view.Active[0])
	}
	resolved := Snapshot{Time: base.Add(time.Minute), Segments: []SegmentSample{{DBID: 2, Content: 0, Role: "p", Status: "u", Mode: "s", Hostname: "sdw1"}}}
	if err := service.Evaluate(resolved); err != nil {
		t.Fatal(err)
	}
	view = service.Snapshot()
	if len(view.Active) != 0 || len(view.History) != 1 || view.History[0].ResolvedAt == nil {
		t.Fatalf("expected resolved history, got active=%d history=%d", len(view.Active), len(view.History))
	}
	if view.History[0].AcknowledgedBy != "alice" {
		t.Fatalf("ack should survive resolution: %+v", view.History[0])
	}

	reloaded := NewService(cfg, zap.NewNop().Sugar()).Snapshot()
	if len(reloaded.History) != 1 || reloaded.History[0].ID != id {
		t.Fatalf("state did not survive reload: %+v", reloaded.History)
	}
	if _, err := service.Acknowledge("missing", "alice"); !errors.Is(err, ErrAlertNotFound) {
		t.Fatalf("expected ErrAlertNotFound, got %v", err)
	}
}

func TestAlertDurationRequiresForPeriod(t *testing.T) {
	cfg := testAlertsConfig(t)
	cfg.HostCPUHigh.Enabled = true
	service := NewService(cfg, zap.NewNop().Sugar())
	base := time.Unix(1700000000, 0)
	hot := Snapshot{Time: base, Hosts: []HostSample{{Hostname: "sdw1", CPUPercent: 95}}}
	if err := service.Evaluate(hot); err != nil {
		t.Fatal(err)
	}
	if len(service.Snapshot().Active) != 0 {
		t.Fatal("alert must not fire before its for duration")
	}
	hot.Time = base.Add(59 * time.Second)
	if err := service.Evaluate(hot); err != nil {
		t.Fatal(err)
	}
	if len(service.Snapshot().Active) != 0 {
		t.Fatal("alert fired before 60s for duration")
	}
	hot.Time = base.Add(60 * time.Second)
	if err := service.Evaluate(hot); err != nil {
		t.Fatal(err)
	}
	view := service.Snapshot()
	if len(view.Active) != 1 || !view.Active[0].StartedAt.Equal(base) {
		t.Fatalf("expected alert after for duration with original start, got %+v", view.Active)
	}
}

func TestUnavailableRuleKeepsExistingAlertAndReportsDataError(t *testing.T) {
	cfg := testAlertsConfig(t)
	cfg.SegmentDown.Enabled = true
	service := NewService(cfg, zap.NewNop().Sugar())
	base := time.Unix(1700000000, 0)

	down := Snapshot{Time: base, Segments: []SegmentSample{{
		DBID: 2, Content: 0, Role: "p", Status: "d", Mode: "s", Hostname: "sdw1",
	}}}
	if err := service.Evaluate(down); err != nil {
		t.Fatal(err)
	}

	partial := Snapshot{
		Time:             base.Add(time.Minute),
		DataErrors:       []DataError{{Source: "segments", Message: "segment config query failed"}},
		UnavailableRules: []string{"segment_down"},
	}
	if err := service.Evaluate(partial); err != nil {
		t.Fatal(err)
	}
	view := service.Snapshot()
	activeRules := make(map[string]int)
	for _, alert := range view.Active {
		activeRules[alert.RuleID]++
	}
	if activeRules["segment_down"] != 1 {
		t.Fatalf("unavailable source must not resolve existing segment_down alert: %+v", view.Active)
	}
	if activeRules["data_collection_error"] != 1 {
		t.Fatalf("expected a data_collection_error warning: %+v", view.Active)
	}

	healthy := Snapshot{Time: base.Add(2 * time.Minute), Segments: []SegmentSample{{
		DBID: 2, Content: 0, Role: "p", Status: "u", Mode: "s", Hostname: "sdw1",
	}}}
	if err := service.Evaluate(healthy); err != nil {
		t.Fatal(err)
	}
	if got := len(service.Snapshot().Active); got != 0 {
		t.Fatalf("recovered snapshot should resolve suppressed and data-error alerts, got %d active", got)
	}
}
