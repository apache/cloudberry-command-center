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
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	pb "github.com/apache/cloudberry-command-center/api/proto/agent_segment"
)

const defaultPXFActuatorURL = "http://127.0.0.1:5888"

type pxfHealthResponse struct {
	Status string `json:"status"`
}

type pxfInfoResponse struct {
	Build struct {
		Version        string `json:"version"`
		PXFIAPIVersion string `json:"pxfApiVersion"`
		Time           string `json:"time"`
	} `json:"build"`
}

type pxfMetricListResponse struct {
	Names []string `json:"names"`
}

type pxfMetricResponse struct {
	Name         string `json:"name"`
	Measurements []struct {
		Statistic string  `json:"statistic"`
		Value     float64 `json:"value"`
	} `json:"measurements"`
}

func pxfActuatorURL() string {
	if value := strings.TrimSpace(os.Getenv("PXF_ACTUATOR_URL")); value != "" {
		return strings.TrimRight(value, "/")
	}
	return defaultPXFActuatorURL
}

func pxfGetJSON(ctx context.Context, client *http.Client, url string, dest interface{}) (int, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, err
	}
	response, err := client.Do(request)
	if err != nil {
		return 0, err
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return response.StatusCode, err
	}
	if dest != nil {
		if err := json.Unmarshal(body, dest); err != nil {
			return response.StatusCode, fmt.Errorf("decode %s: %w", url, err)
		}
	}
	return response.StatusCode, nil
}

func pxfMetricValue(ctx context.Context, client *http.Client, baseURL, name string) (float64, bool) {
	if ctx.Err() != nil {
		return 0, false
	}
	response := pxfMetricResponse{}
	code, err := pxfGetJSON(ctx, client, baseURL+"/actuator/metrics/"+name, &response)
	if err != nil || code < 200 || code >= 300 || len(response.Measurements) == 0 {
		return 0, false
	}
	return response.Measurements[0].Value, true
}

// probePXFService asks the local PXF actuator for health, build info and a
// few metrics. Each call has its own short timeout and the whole probe stops
// when ctx ends, so a hung PXF costs at most the ctx deadline.
func probePXFService(ctx context.Context, baseURL string) *pb.PxfServiceStatus {
	result := &pb.PxfServiceStatus{Status: "UNREACHABLE"}
	client := &http.Client{Timeout: 800 * time.Millisecond}
	baseURL = strings.TrimRight(baseURL, "/")

	health := pxfHealthResponse{}
	code, err := pxfGetJSON(ctx, client, baseURL+"/actuator/health", &health)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	result.Reachable = true
	result.Status = health.Status
	if result.Status == "" {
		result.Status = "UNKNOWN"
	}
	if code >= 400 && result.Status == "UNKNOWN" {
		result.Error = fmt.Sprintf("health endpoint returned HTTP %d", code)
	}

	if ctx.Err() != nil {
		return result
	}
	info := pxfInfoResponse{}
	if _, err := pxfGetJSON(ctx, client, baseURL+"/actuator/info", &info); err == nil {
		result.Version = info.Build.Version
		result.ApiVersion = info.Build.PXFIAPIVersion
		result.BuildTime = info.Build.Time
	}

	if ctx.Err() != nil {
		return result
	}
	list := pxfMetricListResponse{}
	if _, err := pxfGetJSON(ctx, client, baseURL+"/actuator/metrics", &list); err == nil {
		result.MetricCount = int32(len(list.Names))
		for _, name := range list.Names {
			if strings.HasPrefix(name, "pxf.") {
				result.PxfMetricNames = append(result.PxfMetricNames, name)
			}
		}
	}
	if value, ok := pxfMetricValue(ctx, client, baseURL, "jvm.memory.used"); ok && value >= 0 {
		result.JvmMemoryUsedBytes = uint64(value)
	}
	if value, ok := pxfMetricValue(ctx, client, baseURL, "process.cpu.usage"); ok {
		result.ProcessCpuUsage = value
	}
	if value, ok := pxfMetricValue(ctx, client, baseURL, "process.uptime"); ok {
		result.ProcessUptimeSeconds = value
	}
	return result
}
