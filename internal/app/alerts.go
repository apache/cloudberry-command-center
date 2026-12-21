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
	"fmt"
	"time"

	pbm "github.com/apache/cloudberry-command-center/api/proto/agent_coordinator"
	pbc "github.com/apache/cloudberry-command-center/api/proto/common"
	"github.com/apache/cloudberry-command-center/internal/alerts"
	"github.com/apache/cloudberry-command-center/internal/gp"
	"github.com/apache/cloudberry-command-center/internal/storage"
)

func (app *AgentApp) RunAlerts(ctx context.Context) {
	if app.alertService == nil || !app.Config.Alerts.Enabled {
		return
	}
	go app.alertService.Run(ctx, func(evalCtx context.Context) (alerts.Snapshot, error) {
		return gatherAlertSnapshot(evalCtx, app.getCoordinatorServer)
	})
}

func gatherAlertSnapshot(ctx context.Context, grpcServer interface {
	GetGPQueries(context.Context, *pbm.GetGPQueriesReq) (*pbm.GetGPSessionsResponse, error)
	GetMetricsTrend(time.Time, time.Time) (*storage.MetricsTrendReport, error)
}) (alerts.Snapshot, error) {
	now := time.Now()
	snapshot := alerts.Snapshot{
		Time:        now,
		Segments:    make([]alerts.SegmentSample, 0),
		Queries:     make([]alerts.QuerySample, 0),
		Hosts:       make([]alerts.HostSample, 0),
		XIDAge:      make([]alerts.XIDAgeSample, 0),
		Replication: make([]alerts.ReplicationSample, 0),
	}
	addDataError := func(source string, err error, ruleIDs ...string) {
		snapshot.DataErrors = append(snapshot.DataErrors, alerts.DataError{
			Source:  source,
			Message: err.Error(),
		})
		snapshot.UnavailableRules = append(snapshot.UnavailableRules, ruleIDs...)
	}

	segmentConfig, err := gp.GetSegmentConfig(ctx, time.Minute)
	if err != nil {
		addDataError("segments", fmt.Errorf("get segment config: %w", err),
			"segment_down", "mirror_not_in_sync", "cluster_unbalanced")
	} else {
		for _, segment := range segmentConfig {
			snapshot.Segments = append(snapshot.Segments, alerts.SegmentSample{
				DBID:          int32(segment.DBID),
				Content:       int32(segment.Content),
				Role:          segment.Role,
				PreferredRole: segment.PreferredRole,
				Status:        segment.Status,
				Mode:          segment.Mode,
				Hostname:      segment.Hostname,
				Port:          int32(segment.Port),
			})
		}
	}

	querySamples := make([]alerts.QuerySample, 0)
	queriesAvailable := true
	pageToken := ""
	for page := 0; page < 1000; page++ {
		response, queryErr := grpcServer.GetGPQueries(ctx, &pbm.GetGPQueriesReq{
			PageSize:  500,
			PageToken: pageToken,
		})
		if queryErr != nil {
			addDataError("queries", fmt.Errorf("get running queries: %w", queryErr),
				"query_long_running", "query_spill_large", "blocked_session")
			queriesAvailable = false
			break
		}
		for _, session := range response.SessionsState {
			if session == nil || session.RunningQuery == nil || !alertableQueryStatus(session.RunningQueryStatus) {
				continue
			}
			duration := queryDurationSeconds(session, now)
			query := alerts.QuerySample{
				SessID:          session.SessionKey.GetSessId(),
				SSID:            session.RunningQuery.GetSsid(),
				CCNT:            session.RunningQuery.GetCcnt(),
				DurationSeconds: duration,
				SpillBytes:      session.GetQueryMetrics().GetSpill().GetTotalBytes(),
				Status:          session.RunningQueryStatus.String(),
			}
			if info := session.SessionInfo; info != nil {
				query.User = info.GetUser()
				query.Database = info.GetDatabase()
				query.Waiting = info.GetWaiting()
				query.BlockedBySessID = info.GetBlockedBySessId()
				if info.GetWaiting() && info.GetBlockedBySessId() > 0 {
					query.WaitSeconds = waitingDurationSeconds(info, now)
				}
			}
			if info := session.RunningQueryInfo; info != nil {
				query.QueryText = info.GetQueryText()
			}
			querySamples = append(querySamples, query)
		}
		if response.NextPageToken == "" {
			break
		}
		if response.NextPageToken == pageToken {
			addDataError("queries", fmt.Errorf("get running queries: pagination did not advance"),
				"query_long_running", "query_spill_large", "blocked_session")
			queriesAvailable = false
			break
		}
		pageToken = response.NextPageToken
	}
	if queriesAvailable {
		snapshot.Queries = querySamples
	}

	report, err := grpcServer.GetMetricsTrend(time.Time{}, time.Time{})
	if err != nil {
		addDataError("metrics_trend", fmt.Errorf("get metrics trend: %w", err),
			"host_cpu_high", "host_memory_high")
	} else {
		var latest *storage.MetricsTrendFrame
		for _, frame := range report.Frames {
			if frame == nil {
				continue
			}
			if latest == nil || frame.Time.After(latest.Time) {
				latest = frame
			}
		}
		if latest != nil {
			for _, host := range latest.Hosts {
				snapshot.Hosts = append(snapshot.Hosts, hostAlertSample(host))
			}
		}
	}

	xidReport, xidErr := gp.GetClusterXIDAge(ctx, 30*time.Second)
	if xidErr != nil {
		addDataError("xid_age", fmt.Errorf("get cluster XID age: %w", xidErr), "xid_age_high")
	} else {
		for _, database := range xidReport.Databases {
			snapshot.XIDAge = append(snapshot.XIDAge, alerts.XIDAgeSample{
				Database:              database.Database,
				XIDAge:                database.XIDAge,
				MXIDAge:               database.MXIDAge,
				XIDWraparoundPercent:  database.XIDWraparoundPct,
				MXIDWraparoundPercent: database.MXIDWraparoundPct,
				WraparoundPercent:     database.WraparoundPct,
			})
		}
	}

	replication, replErr := gp.GetClusterReplication(ctx, 10*time.Second)
	if replErr != nil {
		addDataError("replication", fmt.Errorf("get cluster replication: %w", replErr), "replication_lag")
	} else {
		for _, stream := range replication.Streams {
			lag := 0.0
			hasLag := false
			for _, candidate := range []*float64{stream.WriteLagSeconds, stream.FlushLagSeconds, stream.ReplayLagSeconds} {
				if candidate != nil && (!hasLag || *candidate > lag) {
					lag = *candidate
					hasLag = true
				}
			}
			snapshot.Replication = append(snapshot.Replication, alerts.ReplicationSample{
				Content:     stream.Content,
				PrimaryHost: stream.PrimaryHost,
				MirrorHost:  stream.MirrorHost,
				State:       stream.State,
				SyncState:   stream.SyncState,
				LagSeconds:  lag,
				HasLag:      hasLag,
			})
		}
	}
	return snapshot, nil
}

func alertableQueryStatus(status pbc.QueryStatus) bool {
	switch status {
	case pbc.QueryStatus_QUERY_STATUS_SUBMIT,
		pbc.QueryStatus_QUERY_STATUS_START,
		pbc.QueryStatus_QUERY_STATUS_CANCELLING:
		return true
	default:
		return false
	}
}

func queryDurationSeconds(session *pbc.SessionState, now time.Time) float64 {
	var started time.Time
	if info := session.SessionInfo; info != nil && info.QueryStart != nil && info.QueryStart.Seconds > 0 {
		started = info.QueryStart.AsTime()
	} else if info := session.RunningQueryInfo; info != nil && info.SubmitTime != nil && info.SubmitTime.Seconds > 0 {
		started = info.SubmitTime.AsTime()
	}
	if started.IsZero() {
		return 0
	}
	seconds := now.Sub(started).Seconds()
	if seconds < 0 {
		return 0
	}
	return seconds
}

func waitingDurationSeconds(info *pbc.SessionInfo, now time.Time) float64 {
	var started time.Time
	if info.StateChange != nil && info.StateChange.Seconds > 0 {
		started = info.StateChange.AsTime()
	} else if info.QueryStart != nil && info.QueryStart.Seconds > 0 {
		started = info.QueryStart.AsTime()
	}
	if started.IsZero() {
		return 0
	}
	seconds := now.Sub(started).Seconds()
	if seconds < 0 {
		return 0
	}
	return seconds
}

// hostAlertSample converts a trend host point into alert inputs in percent.
//
// CPUUsage is a 0..1 busy fraction from the agent, so it is scaled to percent
// to match the host_cpu_high threshold. Memory uses MemTotal-MemAvailable from
// the host rather than the summed RSS of query processes: RSS counts shared
// buffers once per backend and routinely exceeds physical memory. Hosts whose
// agent does not report MemAvailable get 0 so they never raise a false alert.
func hostAlertSample(host storage.HostMetricPoint) alerts.HostSample {
	memoryPercent := 0.0
	if host.MemoryTotalBytes > 0 && host.MemoryAvailableBytes > 0 && host.MemoryAvailableBytes <= host.MemoryTotalBytes {
		used := host.MemoryTotalBytes - host.MemoryAvailableBytes
		memoryPercent = float64(used) / float64(host.MemoryTotalBytes) * 100
	}
	return alerts.HostSample{
		Hostname:      host.HostName,
		CPUPercent:    host.CPUUsage * 100,
		MemoryPercent: memoryPercent,
	}
}
