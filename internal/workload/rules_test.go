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

package workload

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/apache/cloudberry-command-center/internal/config"
)

type fakeExecutor struct {
	queries int
	times   int
	moves   int
	err     error
}

func (f *fakeExecutor) TerminateQuery(context.Context, int32, int32) error {
	f.queries++
	return f.err
}
func (f *fakeExecutor) TerminateSession(context.Context, int64, int64) error {
	f.times++
	return f.err
}
func (f *fakeExecutor) MoveQueryToResourceGroup(context.Context, int32, int32, string) error {
	f.moves++
	return f.err
}

func testRuleConfig(t *testing.T) config.WorkloadRulesConfig {
	cfg := config.DefaultWorkloadRulesConfig()
	cfg.StateFile = filepath.Join(t.TempDir(), "workload_rules_state.json")
	return cfg
}

func TestEvaluateRuleSnapshotConditionsAndScope(t *testing.T) {
	cfg := config.DefaultWorkloadRulesConfig()
	cfg.Rules = []config.WorkloadRuleConfig{
		{
			ID: "long-alice", Name: "Long alice", Enabled: true, Condition: "query_duration_seconds",
			Threshold: 60, Action: "terminate_query", Role: "alice", Database: "db1", ResourceGroup: "rg1",
		},
		{ID: "idle", Enabled: true, Condition: "idle_seconds", Threshold: 100, Action: "terminate_session"},
		{ID: "spill", Enabled: true, Condition: "query_spill_bytes", Threshold: 1024, Action: "terminate_query"},
	}
	snapshot := RuleSnapshot{Sessions: []RuleSession{
		{SessID: 1, SSID: 11, CCNT: 1, User: "alice", Database: "db1", ResourceGroup: "rg1", State: "active", Active: true, DurationSeconds: 120, SpillBytes: 2048},
		{SessID: 2, SSID: 12, CCNT: 1, User: "bob", Database: "db1", ResourceGroup: "rg1", State: "active", Active: true, DurationSeconds: 120, SpillBytes: 2048},
		{SessID: 3, State: "idle", IdleSeconds: 101},
		{SessID: 4, State: "active", Active: true, DurationSeconds: 10, IdleSeconds: 101},
	}}
	matches := evaluateRuleSnapshot(snapshot, cfg)
	ids := make(map[string]int)
	for _, match := range matches {
		ids[match.Rule.ID]++
	}
	if ids["long-alice"] != 1 || ids["idle"] != 1 || ids["spill"] != 2 {
		t.Fatalf("unexpected matches: %+v", ids)
	}
	for _, match := range matches {
		if match.Rule.ID == "long-alice" && match.User != "alice" {
			t.Fatalf("role scope failed: %+v", match)
		}
	}
}

func TestRuleServiceDryRunForAndPersistence(t *testing.T) {
	cfg := testRuleConfig(t)
	cfg.Rules = []config.WorkloadRuleConfig{{
		ID: "long", Name: "Long query", Enabled: true, Condition: "query_duration_seconds",
		Threshold: 60, For: 30 * time.Second, Action: "terminate_query",
	}}
	service := NewRuleService(cfg, zap.NewNop().Sugar())
	base := time.Unix(1700000000, 0)
	session := RuleSession{SessID: 10, SSID: 42, CCNT: 1, State: "active", Active: true, DurationSeconds: 120}
	hot := RuleSnapshot{Time: base, Sessions: []RuleSession{session}}
	if err := service.Evaluate(context.Background(), hot, nil); err != nil {
		t.Fatal(err)
	}
	if len(service.StateView().History) != 0 {
		t.Fatal("rule fired before for duration")
	}
	hot.Time = base.Add(30 * time.Second)
	if err := service.Evaluate(context.Background(), hot, nil); err != nil {
		t.Fatal(err)
	}
	view := service.StateView()
	if len(view.History) != 1 || view.History[0].Result != "dry_run" || view.History[0].Action != "terminate_query" {
		t.Fatalf("expected one dry-run event, got %+v", view.History)
	}
	if err := service.Evaluate(context.Background(), hot, nil); err != nil {
		t.Fatal(err)
	}
	if len(service.StateView().History) != 1 {
		t.Fatal("dry-run event repeated while condition continues")
	}
	reloaded := NewRuleService(cfg, zap.NewNop().Sugar()).StateView()
	if len(reloaded.History) != 1 {
		t.Fatalf("history did not persist: %+v", reloaded.History)
	}
}

func TestRuleServiceEnforceCallsExecutor(t *testing.T) {
	cfg := testRuleConfig(t)
	cfg.Rules = []config.WorkloadRuleConfig{{
		ID: "cancel", Name: "Cancel query", Enabled: true, Condition: "query_duration_seconds",
		Threshold: 60, Action: "terminate_query", Enforce: true,
	}}
	executor := &fakeExecutor{}
	service := NewRuleService(cfg, zap.NewNop().Sugar())
	snapshot := RuleSnapshot{Time: time.Unix(1700000000, 0), Sessions: []RuleSession{
		{SessID: 1, SSID: 42, CCNT: 1, State: "active", Active: true, DurationSeconds: 90},
	}}
	if err := service.Evaluate(context.Background(), snapshot, executor); err != nil {
		t.Fatal(err)
	}
	if executor.queries != 1 {
		t.Fatalf("TerminateQuery calls = %d, want 1", executor.queries)
	}
	view := service.StateView()
	if len(view.History) != 1 || view.History[0].Result != "success" || view.History[0].DryRun {
		t.Fatalf("unexpected enforce history: %+v", view.History)
	}
	if err := service.Evaluate(context.Background(), snapshot, executor); err != nil {
		t.Fatal(err)
	}
	if executor.queries != 1 {
		t.Fatalf("same continuous condition should not trigger twice, got %d", executor.queries)
	}
}
