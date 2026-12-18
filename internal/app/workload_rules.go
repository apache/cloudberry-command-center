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

	"google.golang.org/protobuf/types/known/emptypb"

	pbm "github.com/apache/cloudberry-command-center/api/proto/agent_coordinator"
	pbc "github.com/apache/cloudberry-command-center/api/proto/common"
	"github.com/apache/cloudberry-command-center/internal/workload"
)

func (app *AgentApp) RunWorkloadRules(ctx context.Context) {
	if app.workloadRuleService == nil {
		return
	}
	go app.workloadRuleService.Run(ctx, func(evalCtx context.Context) (workload.RuleSnapshot, error) {
		return gatherWorkloadRuleSnapshot(evalCtx, app.getCoordinatorServer)
	}, &workloadRuleExecutor{actions: app.actionServer})
}

func gatherWorkloadRuleSnapshot(ctx context.Context, grpcServer interface {
	GetGPQueries(context.Context, *pbm.GetGPQueriesReq) (*pbm.GetGPSessionsResponse, error)
}) (workload.RuleSnapshot, error) {
	now := time.Now()
	snapshot := workload.RuleSnapshot{Time: now, Sessions: make([]workload.RuleSession, 0)}
	pageToken := ""
	for page := 0; page < 1000; page++ {
		response, err := grpcServer.GetGPQueries(ctx, &pbm.GetGPQueriesReq{PageSize: 500, PageToken: pageToken})
		if err != nil {
			return workload.RuleSnapshot{}, fmt.Errorf("get queries for workload rules: %w", err)
		}
		for _, session := range response.SessionsState {
			if session == nil || session.SessionInfo == nil {
				continue
			}
			sample := workload.RuleSession{
				SessID:          session.SessionKey.GetSessId(),
				TmID:            session.SessionKey.GetTmId(),
				User:            session.SessionInfo.GetUser(),
				Database:        session.SessionInfo.GetDatabase(),
				ResourceGroup:   session.SessionInfo.GetRsgname(),
				State:           session.SessionInfo.GetState(),
				Active:          alertableQueryStatus(session.RunningQueryStatus) && session.RunningQuery != nil,
				DurationSeconds: queryDurationSeconds(session, now),
				IdleSeconds:     idleDurationSeconds(session.SessionInfo, now),
				SpillBytes:      session.GetQueryMetrics().GetSpill().GetTotalBytes(),
			}
			if session.RunningQuery != nil {
				sample.SSID = session.RunningQuery.GetSsid()
				sample.CCNT = session.RunningQuery.GetCcnt()
			}
			if info := session.RunningQueryInfo; info != nil {
				sample.QueryText = info.GetQueryText()
			}
			snapshot.Sessions = append(snapshot.Sessions, sample)
		}
		if response.NextPageToken == "" {
			break
		}
		if response.NextPageToken == pageToken {
			return workload.RuleSnapshot{}, fmt.Errorf("get queries for workload rules: pagination did not advance")
		}
		pageToken = response.NextPageToken
	}
	return snapshot, nil
}

func idleDurationSeconds(info *pbc.SessionInfo, now time.Time) float64 {
	if info == nil {
		return 0
	}
	var since time.Time
	if info.StateChange != nil && info.StateChange.Seconds > 0 {
		since = info.StateChange.AsTime()
	} else if info.QueryStart != nil && info.QueryStart.Seconds > 0 {
		since = info.QueryStart.AsTime()
	}
	if since.IsZero() {
		return 0
	}
	seconds := now.Sub(since).Seconds()
	if seconds < 0 {
		return 0
	}
	return seconds
}

type workloadRuleExecutor struct {
	actions interface {
		TerminateQuery(context.Context, *pbm.TerminateQueryRequest) (*pbm.TerminateResponse, error)
		TerminateSession(context.Context, *pbm.TerminateSessionRequest) (*pbm.TerminateResponse, error)
		MoveQueryToResourceGroup(context.Context, *pbm.MoveQueryToResourceGroupRequest) (*emptypb.Empty, error)
	}
}

func (e *workloadRuleExecutor) TerminateQuery(ctx context.Context, ssid, ccnt int32) error {
	response, err := e.actions.TerminateQuery(ctx, &pbm.TerminateQueryRequest{
		QueryKey: &pbc.QueryKey{Ssid: ssid, Ccnt: ccnt},
	})
	if err != nil {
		return err
	}
	return terminateStatusError(response)
}

func (e *workloadRuleExecutor) TerminateSession(ctx context.Context, sessID, tmID int64) error {
	response, err := e.actions.TerminateSession(ctx, &pbm.TerminateSessionRequest{
		SessionKey: &pbc.SessionKey{SessId: sessID, TmId: tmID},
	})
	if err != nil {
		return err
	}
	return terminateStatusError(response)
}

func (e *workloadRuleExecutor) MoveQueryToResourceGroup(ctx context.Context, ssid, ccnt int32, resourceGroup string) error {
	_, err := e.actions.MoveQueryToResourceGroup(ctx, &pbm.MoveQueryToResourceGroupRequest{
		QueryKey: &pbc.QueryKey{Ssid: ssid, Ccnt: ccnt}, ResourceGroupName: resourceGroup,
	})
	return err
}

func terminateStatusError(response *pbm.TerminateResponse) error {
	if response == nil {
		return fmt.Errorf("termination returned no response")
	}
	if response.GetStatusCode() != pbm.TerminateResponseStatusCode_TERMINATE_RESPONSE_STATUS_CODE_SUCCESS {
		return fmt.Errorf("termination failed: %s", response.GetStatusText())
	}
	return nil
}
