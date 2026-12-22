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

package httpui

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	pbm "github.com/apache/cloudberry-command-center/api/proto/agent_coordinator"
	pbc "github.com/apache/cloudberry-command-center/api/proto/common"
	ygrpc "github.com/apache/cloudberry-command-center/internal/grpc"
)

func runningState(status pbc.QueryStatus) *pbc.SessionState {
	return &pbc.SessionState{
		RunningQuery:       &pbc.QueryKey{},
		RunningQueryInfo:   &pbc.QueryInfo{},
		RunningQueryStatus: status,
	}
}

func TestIsRunningQuery(t *testing.T) {
	for _, status := range []pbc.QueryStatus{
		pbc.QueryStatus_QUERY_STATUS_SUBMIT,
		pbc.QueryStatus_QUERY_STATUS_START,
		pbc.QueryStatus_QUERY_STATUS_CANCELLING,
	} {
		assert.True(t, ygrpc.IsRunningQuery(runningState(status)), status.String())
	}
	for _, status := range []pbc.QueryStatus{
		pbc.QueryStatus_QUERY_STATUS_UNSPECIFIED,
		pbc.QueryStatus_QUERY_STATUS_DONE,
		pbc.QueryStatus_QUERY_STATUS_QUERY_DONE,
		pbc.QueryStatus_QUERY_STATUS_ERROR,
		pbc.QueryStatus_QUERY_STATUS_CANCELED,
		pbc.QueryStatus_QUERY_STATUS_END,
	} {
		assert.False(t, ygrpc.IsRunningQuery(runningState(status)), status.String())
	}
	noInfo := runningState(pbc.QueryStatus_QUERY_STATUS_START)
	noInfo.RunningQueryInfo = nil
	assert.False(t, ygrpc.IsRunningQuery(noInfo))
}

func TestParseQueriesRequest(t *testing.T) {
	parse := func(query string) (*pbm.GetGPQueriesReq, error) {
		return parseQueriesRequest(httptest.NewRequest(http.MethodGet, "/api/queries?"+query, nil))
	}
	req, err := parse("filter_rsgname=etl&page_size=20&page_token=21")
	require.NoError(t, err)
	assert.True(t, req.RunningOnly)
	assert.EqualValues(t, 20, req.PageSize)
	assert.Equal(t, "21", req.PageToken)
	require.Len(t, req.Filter, 1)
	assert.Equal(t, pbm.SessionFilterEnum_SESSION_FILTER_RSGNAME, req.Filter[0].FieldName)
	assert.Nil(t, req.RunningFilter, "no extra work without a filter")

	req, err = parse("activity=queued&min_duration_sec=1.5&min_spill_bytes=1024")
	require.NoError(t, err)
	assert.Equal(t, pbm.QueryActivity_QUERY_ACTIVITY_QUEUED, req.RunningFilter.GetActivity())
	assert.Equal(t, 1.5, req.RunningFilter.GetMinDurationSeconds())
	assert.EqualValues(t, 1024, req.RunningFilter.GetMinSpillBytes())

	for _, query := range []string{"activity=idle", "min_duration_sec=-1", "min_duration_sec=NaN", "min_spill_bytes=x"} {
		_, err := parse(query)
		assert.Error(t, err, query)
	}
}
