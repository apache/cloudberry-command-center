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

package grpc

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProbePXFService(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/actuator/health":
			_, _ = w.Write([]byte(`{"status":"UP"}`))
		case "/actuator/info":
			_, _ = w.Write([]byte(`{"build":{"version":"2.2.0","pxfApiVersion":"16","time":"2026-11-06T04:56:54.960Z"}}`))
		case "/actuator/metrics":
			_, _ = w.Write([]byte(`{"names":["jvm.memory.used","process.cpu.usage","process.uptime","pxf.records.sent","pxf.bytes.sent"]}`))
		case "/actuator/metrics/jvm.memory.used":
			_, _ = w.Write([]byte(`{"measurements":[{"statistic":"VALUE","value":1234567}]}`))
		case "/actuator/metrics/process.cpu.usage":
			_, _ = w.Write([]byte(`{"measurements":[{"statistic":"VALUE","value":0.25}]}`))
		case "/actuator/metrics/process.uptime":
			_, _ = w.Write([]byte(`{"measurements":[{"statistic":"VALUE","value":42.5}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	status := probePXFService(context.Background(), server.URL)
	require.NotNil(t, status)
	assert.True(t, status.Reachable)
	assert.Equal(t, "UP", status.Status)
	assert.Equal(t, "2.2.0", status.Version)
	assert.Equal(t, "16", status.ApiVersion)
	assert.Equal(t, int32(5), status.MetricCount)
	assert.Equal(t, []string{"pxf.records.sent", "pxf.bytes.sent"}, status.PxfMetricNames)
	assert.Equal(t, uint64(1234567), status.JvmMemoryUsedBytes)
	assert.InDelta(t, 0.25, status.ProcessCpuUsage, 0.001)
	assert.InDelta(t, 42.5, status.ProcessUptimeSeconds, 0.001)
}

func TestProbePXFServiceUnreachable(t *testing.T) {
	status := probePXFService(context.Background(), "http://127.0.0.1:1")
	require.NotNil(t, status)
	assert.False(t, status.Reachable)
	assert.Equal(t, "UNREACHABLE", status.Status)
	assert.NotEmpty(t, status.Error)
}
