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
	"fmt"
	"time"

	"github.com/apache/cloudberry-command-center/internal/config"
)

type ruleMetadata struct {
	Name        string
	Description string
	Unit        string
}

var ruleCatalog = map[string]ruleMetadata{
	"segment_down": {
		Name:        "Segment down",
		Description: "A segment instance has status other than up in gp_segment_configuration.",
	},
	"mirror_not_in_sync": {
		Name:        "Mirror not in sync",
		Description: "A primary/mirror segment is not in synchronized mode (mode != s).",
	},
	"xid_age_high": {
		Name:        "Transaction ID age approaching wraparound",
		Description: "The worst database XID or MXID age across the coordinator and segments is at or above the threshold percent of the wraparound limit.",
		Unit:        "percent",
	},
	"replication_lag": {
		Name:        "Mirror replication lag high",
		Description: "A primary/mirror WAL stream has write/flush/replay lag at or above the threshold seconds.",
		Unit:        "seconds",
	},
	"cluster_unbalanced": {
		Name:        "Cluster unbalanced",
		Description: "A segment is running in a role other than its preferred role.",
	},
	"query_long_running": {
		Name:        "Query running too long",
		Description: "An active query has been running longer than the threshold seconds.",
		Unit:        "seconds",
	},
	"query_spill_large": {
		Name:        "Query spill too large",
		Description: "An active query has spilled more than the threshold bytes.",
		Unit:        "bytes",
	},
	"blocked_session": {
		Name:        "Session blocked on lock",
		Description: "A session is blocked by another session for at least the threshold seconds.",
		Unit:        "seconds",
	},
	"host_cpu_high": {
		Name:        "Host CPU high",
		Description: "A host's latest CPU usage is at or above the threshold percent.",
		Unit:        "percent",
	},
	"host_memory_high": {
		Name:        "Host memory high",
		Description: "A host's latest memory usage is at or above the threshold percent.",
		Unit:        "percent",
	},
	"data_collection_error": {
		Name:        "Alert data collection failed",
		Description: "A data source used by alert evaluation failed; other rules continue on the available sources.",
	},
}

var ruleOrder = []string{
	"segment_down", "mirror_not_in_sync", "xid_age_high", "replication_lag", "cluster_unbalanced", "query_long_running",
	"query_spill_large", "blocked_session", "host_cpu_high", "host_memory_high", "data_collection_error",
}

func ruleConfig(cfg config.AlertsConfig, id string) config.AlertRuleConfig {
	switch id {
	case "segment_down":
		return cfg.SegmentDown
	case "mirror_not_in_sync":
		return cfg.MirrorNotInSync
	case "xid_age_high":
		return cfg.XIDAgeHigh
	case "replication_lag":
		return cfg.ReplicationLag
	case "cluster_unbalanced":
		return cfg.ClusterUnbalanced
	case "query_long_running":
		return cfg.QueryLongRunning
	case "query_spill_large":
		return cfg.QuerySpillLarge
	case "blocked_session":
		return cfg.BlockedSession
	case "host_cpu_high":
		return cfg.HostCPUHigh
	case "host_memory_high":
		return cfg.HostMemoryHigh
	case "data_collection_error":
		return cfg.DataCollectionError
	}
	return config.AlertRuleConfig{}
}

func RuleViews(cfg config.AlertsConfig) []RuleView {
	views := make([]RuleView, 0, len(ruleOrder))
	for _, id := range ruleOrder {
		rule := ruleConfig(cfg, id)
		meta := ruleCatalog[id]
		views = append(views, RuleView{
			ID:            id,
			Name:          meta.Name,
			Description:   meta.Description,
			Severity:      rule.Severity,
			Enabled:       rule.Enabled,
			Threshold:     rule.Threshold,
			ThresholdUnit: meta.Unit,
			ForSeconds:    rule.For.Seconds(),
		})
	}
	return views
}

func EvaluateSnapshot(snapshot Snapshot, cfg config.AlertsConfig) []Finding {
	findings := make([]Finding, 0)
	if rule := cfg.SegmentDown; rule.Enabled && !snapshot.RuleSuppressed("segment_down") {
		for _, segment := range snapshot.Segments {
			if segment.Status == "u" {
				continue
			}
			findings = append(findings, Finding{
				RuleID:      "segment_down",
				Fingerprint: fmt.Sprintf("segment_down:dbid=%d", segment.DBID),
				Severity:    rule.Severity,
				Title:       fmt.Sprintf("Segment %d (%s) is down", segment.Content, segment.Role),
				Detail:      fmt.Sprintf("host=%s port=%d status=%s", segment.Hostname, segment.Port, segment.Status),
				Target:      fmt.Sprintf("content=%d role=%s host=%s", segment.Content, segment.Role, segment.Hostname),
				Value:       1,
				For:         rule.For,
			})
		}
	}

	if rule := cfg.MirrorNotInSync; rule.Enabled && !snapshot.RuleSuppressed("mirror_not_in_sync") {
		for _, segment := range snapshot.Segments {
			if segment.Content < 0 || segment.Mode == "s" {
				continue
			}
			findings = append(findings, Finding{
				RuleID:      "mirror_not_in_sync",
				Fingerprint: fmt.Sprintf("mirror_not_in_sync:dbid=%d", segment.DBID),
				Severity:    rule.Severity,
				Title:       fmt.Sprintf("Segment %d (%s) is not in sync", segment.Content, segment.Role),
				Detail:      fmt.Sprintf("host=%s port=%d mode=%s status=%s", segment.Hostname, segment.Port, segment.Mode, segment.Status),
				Target:      fmt.Sprintf("content=%d role=%s host=%s", segment.Content, segment.Role, segment.Hostname),
				Value:       1,
				For:         rule.For,
			})
		}
	}

	if rule := cfg.ClusterUnbalanced; rule.Enabled && !snapshot.RuleSuppressed("cluster_unbalanced") {
		for _, segment := range snapshot.Segments {
			if segment.Content < 0 || segment.Role == segment.PreferredRole {
				continue
			}
			findings = append(findings, Finding{
				RuleID:      "cluster_unbalanced",
				Fingerprint: fmt.Sprintf("cluster_unbalanced:dbid=%d", segment.DBID),
				Severity:    rule.Severity,
				Title:       fmt.Sprintf("Segment %d is acting as %s (preferred %s)", segment.Content, segment.Role, segment.PreferredRole),
				Detail:      fmt.Sprintf("host=%s port=%d", segment.Hostname, segment.Port),
				Target:      fmt.Sprintf("content=%d role=%s preferred=%s", segment.Content, segment.Role, segment.PreferredRole),
				Value:       1,
				For:         rule.For,
			})
		}
	}

	if rule := cfg.XIDAgeHigh; rule.Enabled && rule.Threshold > 0 && !snapshot.RuleSuppressed("xid_age_high") {
		for _, db := range snapshot.XIDAge {
			if db.WraparoundPercent < rule.Threshold {
				continue
			}
			findings = append(findings, Finding{
				RuleID:      "xid_age_high",
				Fingerprint: fmt.Sprintf("xid_age_high:database=%s", db.Database),
				Severity:    rule.Severity,
				Title:       fmt.Sprintf("Database %s transaction ID age %.2f%% of wraparound", db.Database, db.WraparoundPercent),
				Detail: fmt.Sprintf(
					"xid_age=%d (%.2f%%), mxid_age=%d (%.2f%%)",
					db.XIDAge, db.XIDWraparoundPercent, db.MXIDAge, db.MXIDWraparoundPercent,
				),
				Target:    fmt.Sprintf("database=%s", db.Database),
				Value:     db.WraparoundPercent,
				Threshold: rule.Threshold,
				Unit:      "percent",
				For:       rule.For,
			})
		}
	}

	if rule := cfg.ReplicationLag; rule.Enabled && rule.Threshold > 0 && !snapshot.RuleSuppressed("replication_lag") {
		for _, stream := range snapshot.Replication {
			if !stream.HasLag || stream.LagSeconds < rule.Threshold {
				continue
			}
			label := fmt.Sprintf("Content %d", stream.Content)
			if stream.Content < 0 {
				label = "Coordinator standby"
			}
			findings = append(findings, Finding{
				RuleID:      "replication_lag",
				Fingerprint: fmt.Sprintf("replication_lag:content=%d", stream.Content),
				Severity:    rule.Severity,
				Title:       fmt.Sprintf("%s replication lag %s", label, formatDuration(stream.LagSeconds)),
				Detail:      fmt.Sprintf("primary=%s mirror=%s state=%s sync_state=%s", stream.PrimaryHost, stream.MirrorHost, stream.State, stream.SyncState),
				Target:      fmt.Sprintf("content=%d primary=%s mirror=%s", stream.Content, stream.PrimaryHost, stream.MirrorHost),
				Value:       stream.LagSeconds,
				Threshold:   rule.Threshold,
				Unit:        "seconds",
				For:         rule.For,
			})
		}
	}

	if rule := cfg.QueryLongRunning; rule.Enabled && rule.Threshold > 0 && !snapshot.RuleSuppressed("query_long_running") {
		for _, query := range snapshot.Queries {
			if query.DurationSeconds < rule.Threshold {
				continue
			}
			findings = append(findings, Finding{
				RuleID:      "query_long_running",
				Fingerprint: fmt.Sprintf("query_long_running:ssid=%d,ccnt=%d", query.SSID, query.CCNT),
				Severity:    rule.Severity,
				Title:       fmt.Sprintf("Query %d/%d running for %s", query.SSID, query.CCNT, formatDuration(query.DurationSeconds)),
				Detail:      queryDetail(query),
				Target:      fmt.Sprintf("ssid=%d ccnt=%d", query.SSID, query.CCNT),
				Value:       query.DurationSeconds,
				Threshold:   rule.Threshold,
				Unit:        "seconds",
				For:         rule.For,
			})
		}
	}

	if rule := cfg.QuerySpillLarge; rule.Enabled && rule.Threshold > 0 && !snapshot.RuleSuppressed("query_spill_large") {
		for _, query := range snapshot.Queries {
			if float64(query.SpillBytes) < rule.Threshold {
				continue
			}
			findings = append(findings, Finding{
				RuleID:      "query_spill_large",
				Fingerprint: fmt.Sprintf("query_spill_large:ssid=%d,ccnt=%d", query.SSID, query.CCNT),
				Severity:    rule.Severity,
				Title:       fmt.Sprintf("Query %d/%d spilled %s", query.SSID, query.CCNT, formatBytes(query.SpillBytes)),
				Detail:      queryDetail(query),
				Target:      fmt.Sprintf("ssid=%d ccnt=%d", query.SSID, query.CCNT),
				Value:       float64(query.SpillBytes),
				Threshold:   rule.Threshold,
				Unit:        "bytes",
				For:         rule.For,
			})
		}
	}

	if rule := cfg.BlockedSession; rule.Enabled && rule.Threshold > 0 && !snapshot.RuleSuppressed("blocked_session") {
		for _, query := range snapshot.Queries {
			if !query.Waiting || query.BlockedBySessID == 0 || query.WaitSeconds < rule.Threshold {
				continue
			}
			findings = append(findings, Finding{
				RuleID:      "blocked_session",
				Fingerprint: fmt.Sprintf("blocked_session:sessid=%d", query.SessID),
				Severity:    rule.Severity,
				Title:       fmt.Sprintf("Session %d blocked on lock for %s", query.SessID, formatDuration(query.WaitSeconds)),
				Detail:      fmt.Sprintf("blocked by session %d; %s", query.BlockedBySessID, queryDetail(query)),
				Target:      fmt.Sprintf("session=%d blockedBy=%d", query.SessID, query.BlockedBySessID),
				Value:       query.WaitSeconds,
				Threshold:   rule.Threshold,
				Unit:        "seconds",
				For:         rule.For,
			})
		}
	}

	if rule := cfg.HostCPUHigh; rule.Enabled && rule.Threshold > 0 && !snapshot.RuleSuppressed("host_cpu_high") {
		for _, host := range snapshot.Hosts {
			if host.CPUPercent < rule.Threshold {
				continue
			}
			findings = append(findings, Finding{
				RuleID:      "host_cpu_high",
				Fingerprint: fmt.Sprintf("host_cpu_high:host=%s", host.Hostname),
				Severity:    rule.Severity,
				Title:       fmt.Sprintf("Host %s CPU %.1f%%", host.Hostname, host.CPUPercent),
				Detail:      fmt.Sprintf("threshold %.2f%%", rule.Threshold),
				Target:      fmt.Sprintf("host=%s", host.Hostname),
				Value:       host.CPUPercent,
				Threshold:   rule.Threshold,
				Unit:        "percent",
				For:         rule.For,
			})
		}
	}

	if rule := cfg.HostMemoryHigh; rule.Enabled && rule.Threshold > 0 && !snapshot.RuleSuppressed("host_memory_high") {
		for _, host := range snapshot.Hosts {
			if host.MemoryPercent < rule.Threshold {
				continue
			}
			findings = append(findings, Finding{
				RuleID:      "host_memory_high",
				Fingerprint: fmt.Sprintf("host_memory_high:host=%s", host.Hostname),
				Severity:    rule.Severity,
				Title:       fmt.Sprintf("Host %s memory %.1f%%", host.Hostname, host.MemoryPercent),
				Detail:      fmt.Sprintf("threshold %.2f%%", rule.Threshold),
				Target:      fmt.Sprintf("host=%s", host.Hostname),
				Value:       host.MemoryPercent,
				Threshold:   rule.Threshold,
				Unit:        "percent",
				For:         rule.For,
			})
		}
	}
	if rule := cfg.DataCollectionError; rule.Enabled {
		for _, dataErr := range snapshot.DataErrors {
			findings = append(findings, Finding{
				RuleID:      "data_collection_error",
				Fingerprint: fmt.Sprintf("data_collection_error:source=%s", dataErr.Source),
				Severity:    rule.Severity,
				Title:       fmt.Sprintf("Alert data source %s failed", dataErr.Source),
				Detail:      dataErr.Message,
				Target:      fmt.Sprintf("source=%s", dataErr.Source),
				Value:       1,
				For:         rule.For,
			})
		}
	}
	return findings
}

func queryDetail(query QuerySample) string {
	text := query.QueryText
	if len(text) > 120 {
		text = text[:120] + "…"
	}
	return fmt.Sprintf("user=%s database=%s text=%q", query.User, query.Database, text)
}

func formatDuration(seconds float64) string {
	if seconds < 60 {
		return fmt.Sprintf("%.0fs", seconds)
	}
	if seconds < 3600 {
		return fmt.Sprintf("%.0fm", seconds/60)
	}
	return fmt.Sprintf("%.1fh", seconds/3600)
}

func formatBytes(bytes int64) string {
	units := []string{"B", "KB", "MB", "GB", "TB"}
	value := float64(bytes)
	index := 0
	for value >= 1024 && index < len(units)-1 {
		value /= 1024
		index++
	}
	return fmt.Sprintf("%.1f %s", value, units[index])
}

// Ensure duration comparisons stay easy to reason about when config supplies
// sub-second values in tests.
func hasElapsed(since, now time.Time, forDuration time.Duration) bool {
	return now.Sub(since) >= forDuration
}
