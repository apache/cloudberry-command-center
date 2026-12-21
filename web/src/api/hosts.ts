/*
 * Licensed to the Apache Software Foundation (ASF) under one or more
 * contributor license agreements. See the NOTICE file distributed
 * with this work for additional information regarding copyright
 * ownership. The ASF licenses this file to You under the Apache
 * License, Version 2.0 (the "License"); you may not use this file
 * except in compliance with the License. You may obtain a copy of the
 * License at
 *
 *    http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or
 * implied. See the License for the specific language governing
 * permissions and limitations under the License.
 */

import { encodePathSegment, get, type RequestOptions } from "./http";
import type { DataQuality, QueryKey, RuntimeMetrics, SkewInfo } from "./types";

// ---------------------------------------------------------------------------
// Hosts running queries
// ---------------------------------------------------------------------------

export interface RunningHostInfo {
  hostName: string;
  segindex: number[];
  activeQueries: number;
  activeSlices: number;
  cpuUsage: number;
  memoryUsage: number;
  diskUsage: number;
  spillBytes: number;
  skew: SkewInfo | null;
  dataQuality: DataQuality | null;
  avg5: number;
  diskReads: number;
  diskWrites: number;
  totalSessions: number;
}

export interface HostsRunningQueriesResponse {
  hosts: RunningHostInfo[];
}

export interface HostRunningQueryInfo {
  queryKey: QueryKey | null;
  userName: string;
  dbName: string;
  queryText: string;
  runtimeMetrics: RuntimeMetrics | null;
  skew: SkewInfo | null;
  dataQuality: DataQuality | null;
  state: string;
  isIdle: boolean;
}

export interface HostRunningQueriesResponse {
  hostName: string;
  segindex: number[];
  queries: HostRunningQueryInfo[];
  dataQuality: DataQuality | null;
  nextPageToken: string;
}

export function getHostsRunningQueries(options: RequestOptions = {}) {
  return get<HostsRunningQueriesResponse>("/api/hosts/running-queries", options);
}

export interface MetricsTrendClusterPoint {
  cpuUsageAvg: number;
  cpuUsageMax: number;
  memoryUsedBytes: number;
  memoryTotalBytes: number;
  activeQueries: number;
  spillBytes: number;
  diskReadBytes: number;
  diskWriteBytes: number;
  hostCount: number;
}

export interface MetricsTrendHostPoint {
  hostName: string;
  segindex: number[];
  cpuUsage: number;
  avg5: number;
  /** Summed RSS of query processes on the host, not host memory usage. */
  memoryUsage: number;
  memoryTotalBytes: number;
  /** Host MemAvailable; 0 (or absent) when the agent does not report it. */
  memoryAvailableBytes?: number;
  activeQueries: number;
  activeSlices: number;
  spillBytes: number;
  diskReadBytes: number;
  diskWriteBytes: number;
}

export interface MetricsTrendFrame {
  time: string;
  cluster: MetricsTrendClusterPoint;
  hosts: MetricsTrendHostPoint[];
}

export interface MetricsTrendResponse {
  generatedAt: string;
  from: string;
  to: string;
  frames: MetricsTrendFrame[];
  hostNames: string[];
}

export function getMetricsTrend(params: { from?: string; to?: string } = {}, options: RequestOptions = {}) {
  const q = new URLSearchParams();
  if (params.from) q.set("from", params.from);
  if (params.to) q.set("to", params.to);
  const qs = q.toString();
  return get<MetricsTrendResponse>(`/api/metrics/trends${qs ? `?${qs}` : ""}`, options);
}

export function getHostRunningQueries(
  hostName: string,
  params: { pageSize?: number; pageToken?: string } = {},
  options: RequestOptions = {},
) {
  const q = new URLSearchParams();
  if (params.pageSize) q.set("page_size", String(params.pageSize));
  if (params.pageToken) q.set("page_token", params.pageToken);
  const qs = q.toString();
  return get<HostRunningQueriesResponse>(
    `/api/hosts/${encodePathSegment(hostName)}/running-queries${qs ? `?${qs}` : ""}`,
    options,
  );
}
