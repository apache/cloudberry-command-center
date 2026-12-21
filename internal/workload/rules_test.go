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
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/apache/cloudberry-command-center/internal/audit"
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
		Threshold: 60, Action: "terminate_query", Enforce: true, Role: "etl",
	}}
	executor := &fakeExecutor{}
	service := NewRuleService(cfg, zap.NewNop().Sugar())
	snapshot := RuleSnapshot{Time: time.Unix(1700000000, 0), Sessions: []RuleSession{
		{SessID: 1, SSID: 42, CCNT: 1, User: "etl", State: "active", Active: true, DurationSeconds: 90},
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

func TestEvaluateRuleSnapshotSkipsSuperusersAndOwnSessions(t *testing.T) {
	cfg := config.DefaultWorkloadRulesConfig()
	cfg.Rules = []config.WorkloadRuleConfig{
		{ID: "long", Enabled: true, Condition: "query_duration_seconds", Threshold: 60, Action: "terminate_query"},
		{ID: "long-su", Enabled: true, Condition: "query_duration_seconds", Threshold: 60, Action: "terminate_query", IncludeSuperusers: true},
	}
	snapshot := RuleSnapshot{Sessions: []RuleSession{
		{SessID: 1, SSID: 11, CCNT: 1, User: "gpadmin", Superuser: true, Active: true, DurationSeconds: 120},
		{SessID: 2, SSID: 12, CCNT: 1, User: "cc", ApplicationName: "cloudberry-command-center-sql-editor", Active: true, DurationSeconds: 120},
		{SessID: 3, SSID: 13, CCNT: 1, User: "cc", ApplicationName: "cloudberry-command-center", Superuser: true, Active: true, DurationSeconds: 120},
		{SessID: 4, SSID: 14, CCNT: 1, User: "alice", ApplicationName: "psql", Active: true, DurationSeconds: 120},
	}}
	got := make(map[string][]int64)
	for _, match := range evaluateRuleSnapshot(snapshot, cfg) {
		got[match.Rule.ID] = append(got[match.Rule.ID], match.SessID)
	}
	if len(got["long"]) != 1 || got["long"][0] != 4 {
		t.Fatalf("default rule must skip superuser and CC sessions, got %v", got["long"])
	}
	if len(got["long-su"]) != 2 || got["long-su"][0] != 1 || got["long-su"][1] != 4 {
		t.Fatalf("include_superusers rule should match superuser but never CC sessions, got %v", got["long-su"])
	}
}

func TestRuleServiceEnforceWritesAuditLog(t *testing.T) {
	cfg := testRuleConfig(t)
	cfg.Rules = []config.WorkloadRuleConfig{
		{ID: "cancel", Enabled: true, Condition: "query_duration_seconds", Threshold: 60, Action: "terminate_query", Enforce: true, Role: "etl"},
		{ID: "watch", Enabled: true, Condition: "query_spill_bytes", Threshold: 1, Action: "terminate_query"},
	}
	logger := audit.NewLogger(filepath.Join(t.TempDir(), "audit.jsonl"), 10)
	service := NewRuleService(cfg, zap.NewNop().Sugar())
	service.SetAuditLogger(logger)
	executor := &fakeExecutor{err: errors.New("boom")}
	snapshot := RuleSnapshot{Time: time.Unix(1700000000, 0), Sessions: []RuleSession{
		{SessID: 1, SSID: 42, CCNT: 3, User: "etl", Database: "dw", Active: true, DurationSeconds: 90, SpillBytes: 10},
	}}
	if err := service.Evaluate(context.Background(), snapshot, executor); err != nil {
		t.Fatal(err)
	}
	entries := logger.List(10)
	if len(entries) != 1 {
		t.Fatalf("expected one audit entry for the enforced rule only, got %+v", entries)
	}
	entry := entries[0]
	if entry.User != "workload-rule:cancel" || entry.Action != "workload_rule.terminate_query" || entry.Outcome != "failure" {
		t.Fatalf("unexpected audit entry: %+v", entry)
	}
	if !strings.Contains(entry.Target, "ssid=42 ccnt=3") || !strings.Contains(entry.Target, "error=boom") {
		t.Fatalf("audit target should name the query and the error: %q", entry.Target)
	}
}

func TestNeedsSuperuserInfo(t *testing.T) {
	cfg := config.DefaultWorkloadRulesConfig()
	if NeedsSuperuserInfo(cfg) {
		t.Fatal("no rules should not need superuser info")
	}
	cfg.Rules = []config.WorkloadRuleConfig{{ID: "a", Enabled: true, IncludeSuperusers: true}}
	if NeedsSuperuserInfo(cfg) {
		t.Fatal("include_superusers rules do not need superuser info")
	}
	cfg.Rules = append(cfg.Rules, config.WorkloadRuleConfig{ID: "b", Enabled: true})
	if !NeedsSuperuserInfo(cfg) {
		t.Fatal("a rule that skips superusers needs superuser info")
	}
}
