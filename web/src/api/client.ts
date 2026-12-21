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

/**
 * API client for the Apache Cloudberry Command Center JSON REST API.
 *
 * All endpoints are relative to the current origin (same-origin requests).
 * During development, Vite proxies /api/* to the Go backend.
 */

export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message);
    this.name = "ApiError";
  }
}

async function request<T>(url: string, init?: RequestInit): Promise<T> {
  const resp = await fetch(url, init);
  if (!resp.ok) {
    if (resp.status === 401 && !url.startsWith("/api/auth/")) {
      window.dispatchEvent(new Event("cc:unauthorized"));
    }
    let msg = resp.statusText;
    try {
      const body = (await resp.json()) as { error?: string };
      if (body.error) msg = body.error;
    } catch {
      // ignore parse errors
    }
    throw new ApiError(resp.status, msg);
  }
  return resp.json() as Promise<T>;
}

function get<T>(url: string): Promise<T> {
  return request<T>(url);
}

function post<T>(url: string, body: unknown): Promise<T> {
  return request<T>(url, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
}

export type AuthRole = "basic" | "operator" | "admin";

export interface AuthUser {
  username: string;
  role: AuthRole;
  expiresAt?: string;
}

export interface AuthStatusResponse {
  enabled: boolean;
  authenticated: boolean;
  user?: AuthUser;
}

export function getAuthMe() {
  return get<AuthStatusResponse>("/api/auth/me");
}

export function loginUser(username: string, password: string) {
  return post<AuthStatusResponse>("/api/auth/login", { username, password });
}

export function logoutUser() {
  return post<{ ok: boolean }>("/api/auth/logout", {});
}

export interface AuditLogEntry {
  id: string;
  time: string;
  user: string;
  role: string;
  action: string;
  target: string;
  outcome: string;
  status: number;
  clientIp: string;
}

export interface AuditLogResponse {
  entries: AuditLogEntry[];
}

export function getAuditLog(limit = 200) {
  return get<AuditLogResponse>(`/api/audit-log?limit=${limit}`);
}

export interface DatabaseRoleInfo {
  name: string;
  canLogin: boolean;
  superuser: boolean;
  createDb: boolean;
  createRole: boolean;
  inherit: boolean;
  validUntil?: string;
  effectiveRole: AuthRole;
  roleSource: string;
  memberOf: string[];
}

export interface RolesResponse {
  roles: DatabaseRoleInfo[];
  adminRoles: string[];
  operatorRoles: string[];
}

export function getRoles() {
  return get<RolesResponse>("/api/roles");
}

export interface AlertItem {
  id: string;
  ruleId: string;
  ruleName: string;
  severity: "critical" | "warning";
  fingerprint: string;
  title: string;
  detail: string;
  target: string;
  value?: number;
  threshold?: number;
  unit?: string;
  startedAt: string;
  firedAt: string;
  lastSeenAt: string;
  resolvedAt?: string;
  acknowledgedAt?: string;
  acknowledgedBy?: string;
}

export interface AlertRuleView {
  id: string;
  name: string;
  description: string;
  severity: string;
  enabled: boolean;
  threshold: number;
  thresholdUnit: string;
  forSeconds: number;
}

export interface AlertsSummary {
  active: number;
  critical: number;
  warning: number;
  acknowledged: number;
}

export interface AlertsResponse {
  generatedAt: string;
  enabled: boolean;
  evaluationIntervalSeconds: number;
  stateFile: string;
  active: AlertItem[];
  history: AlertItem[];
  rules: AlertRuleView[];
  summary: AlertsSummary;
}

export function getAlerts() {
  return get<AlertsResponse>("/api/alerts");
}

export function ackAlert(id: string) {
  return post<AlertItem>("/api/alerts/ack", { id });
}

export type SqlExplainMode = "none" | "plan" | "analyze";

export interface SqlMeta {
  enabled: boolean;
  databases: string[];
  defaultDatabase: string;
  maxRows: number;
  statementTimeoutSeconds: number;
  canWrite: boolean;
  writeRoles: string[];
  allowedRoles: string[];
}

export interface SqlHistoryEntry {
  id: string;
  database: string;
  sql: string;
  explain: SqlExplainMode;
  readOnly: boolean;
  success: boolean;
  error?: string;
  rowCount: number;
  truncated: boolean;
  durationMs: number;
  executedAt: string;
}

export interface SqlHistoryResponse {
  entries: SqlHistoryEntry[];
}

export interface SqlExecuteRequest {
  database: string;
  sql: string;
  explain: SqlExplainMode;
  allowWrite: boolean;
  limit: number;
}

export interface SqlExecuteResult {
  database: string;
  sql: string;
  explain: SqlExplainMode;
  readOnly: boolean;
  columns: string[];
  rows: unknown[][];
  rowCount: number;
  limit: number;
  truncated: boolean;
  commandTag: string;
  durationMs: number;
}

export function getSqlMeta() {
  return get<SqlMeta>("/api/sql/meta");
}

export function getSqlHistory() {
  return get<SqlHistoryResponse>("/api/sql/history");
}

export function executeSql(request: SqlExecuteRequest) {
  return post<SqlExecuteResult>("/api/sql/execute", request);
}

export interface ResourceQueueAttribute {
  name: string;
  value: string;
  typeId?: number;
}

export interface ResourceQueueUsage {
  countValue: number;
  costValue: number;
  memoryLimit: number;
  memoryValue: number;
  waiters: number;
  holders: number;
}

export interface ResourceQueueInfo {
  oid: number;
  name: string;
  countLimit: number;
  costLimit: number;
  overcommit: boolean;
  ignoreCostLimit: number;
  usage: ResourceQueueUsage;
  roles: string[];
  attributes: ResourceQueueAttribute[];
}

export interface WorkloadQueuesResponse {
  mode: string;
  supported: boolean;
  queues: ResourceQueueInfo[];
  generatedAt: string;
  message?: string;
}

export function getWorkloadQueues() {
  return get<WorkloadQueuesResponse>("/api/workload/queues");
}

export interface WorkloadRuleView {
  id: string;
  name: string;
  enabled: boolean;
  condition: string;
  threshold: number;
  thresholdUnit: string;
  forSeconds: number;
  role?: string;
  database?: string;
  resourceGroup?: string;
  action: string;
  targetResourceGroup?: string;
  enforce: boolean;
  mode: "dry-run" | "enforce";
}

export interface WorkloadRuleEvent {
  id: string;
  time: string;
  ruleId: string;
  ruleName: string;
  condition: string;
  value: number;
  threshold: number;
  unit: string;
  sessId?: number;
  tmId?: number;
  ssid?: number;
  ccnt?: number;
  user?: string;
  database?: string;
  resourceGroup?: string;
  queryText?: string;
  action: string;
  dryRun: boolean;
  result: string;
  error?: string;
}

export interface WorkloadRuleSummary {
  total: number;
  enabled: number;
  dryRun: number;
  enforce: number;
  events: number;
  errors: number;
}

export interface WorkloadRulesResponse {
  generatedAt: string;
  enabled: boolean;
  evaluationIntervalSeconds: number;
  stateFile: string;
  rules: WorkloadRuleView[];
  history: WorkloadRuleEvent[];
  summary: WorkloadRuleSummary;
}

export function getWorkloadRules() {
  return get<WorkloadRulesResponse>("/api/workload/rules");
}

// ─── Read endpoints ──────────────────────────────────────────────

export interface GetSessionsParams {
  showSystem?: boolean;
  showQueryType?: string;
  pageSize?: number;
  pageToken?: string;
  sort?: string[];
  filters?: Record<string, string>;
}

export function getSessions(params: GetSessionsParams = {}) {
  const q = new URLSearchParams();
  if (params.showSystem) q.set("show_system", "true");
  if (params.showQueryType) q.set("show_query_type", params.showQueryType);
  if (params.pageSize) q.set("page_size", String(params.pageSize));
  if (params.pageToken) q.set("page_token", params.pageToken);
  params.sort?.forEach((s) => q.append("sort", s));
  if (params.filters) {
    for (const [k, v] of Object.entries(params.filters)) {
      q.set(k, v);
    }
  }
  const qs = q.toString();
  return get<SessionsResponse>(`/api/sessions${qs ? "?" + qs : ""}`);
}

export function getSession(sessId: number) {
  return get<SessionResponse>(`/api/session/${sessId}`);
}

export interface GetQueriesParams {
  pageSize?: number;
  pageToken?: string;
  sort?: string[];
  filters?: Record<string, string>;
}

export function getQueries(params: GetQueriesParams = {}) {
  const q = new URLSearchParams();
  if (params.pageSize) q.set("page_size", String(params.pageSize));
  if (params.pageToken) q.set("page_token", params.pageToken);
  params.sort?.forEach((s) => q.append("sort", s));
  if (params.filters) {
    for (const [k, v] of Object.entries(params.filters)) {
      q.set(k, v);
    }
  }
  const qs = q.toString();
  return get<QueriesResponse>(`/api/queries${qs ? "?" + qs : ""}`);
}

export function getQuery(ssid: number, ccnt: number) {
  return get<QueryResponse>(`/api/query/${ssid}/${ccnt}`);
}

export function getQueryRunningMetrics(ssid: number, ccnt: number) {
  return get<QueryRunningMetricsResponse>(`/api/query/${ssid}/${ccnt}/running-metrics`);
}

/**
 * Fetch the plan replay. By default every frame carries its totals and only
 * the newest frame carries cells; pass `at` (a frame time) to get the cells of
 * that frame instead.
 */
export function getQueryRuntimeReplay(ssid: number, ccnt: number, at?: string) {
  const qs = at ? `?at=${encodeURIComponent(at)}` : "";
  return get<QueryRuntimeReplayResponse>(`/api/query/${ssid}/${ccnt}/replay${qs}`);
}

export interface GetPidProcInfoParams {
  hostname?: string;
  ssid: number;
  ccnt?: number;
  segindex?: number;
  sliceId?: number;
  pageSize?: number;
  pageToken?: string;
}

export function getPidProcInfo(params: GetPidProcInfoParams) {
  const q = new URLSearchParams();
  if (params.hostname) q.set("hostname", params.hostname);
  q.set("ssid", String(params.ssid));
  if (params.ccnt !== undefined) q.set("ccnt", String(params.ccnt));
  if (params.segindex !== undefined) q.set("segindex", String(params.segindex));
  if (params.sliceId !== undefined) q.set("slice_id", String(params.sliceId));
  if (params.pageSize) q.set("page_size", String(params.pageSize));
  if (params.pageToken) q.set("page_token", params.pageToken);
  return get<PidProcInfoResponse>(`/api/procfs/pid-proc-info?${q.toString()}`);
}

export function getSessionStats() {
  return get<SessionStatsResponse>("/api/stats/sessions");
}

export function getLocks() {
  return get<LocksResponse>("/api/locks");
}

export interface QueryHistoryParams {
  from?: string;
  to?: string;
  user?: string;
  database?: string;
  status?: string;
  statKind?: string;
  queryText?: string;
  minDurationSec?: number;
  maxDurationSec?: number;
  showSystem?: boolean;
  page?: number;
  pageSize?: number;
}

export function getQueryHistory(params: QueryHistoryParams = {}) {
  const q = new URLSearchParams();
  if (params.from) q.set("from", params.from);
  if (params.to) q.set("to", params.to);
  if (params.user) q.set("user", params.user);
  if (params.database) q.set("database", params.database);
  if (params.status) q.set("status", params.status);
  if (params.statKind) q.set("stat_kind", params.statKind);
  if (params.queryText) q.set("q", params.queryText);
  if (params.minDurationSec !== undefined) {
    q.set("min_duration_sec", String(params.minDurationSec));
  }
  if (params.maxDurationSec !== undefined) {
    q.set("max_duration_sec", String(params.maxDurationSec));
  }
  if (params.showSystem) q.set("show_system", "true");
  if (params.page) q.set("page", String(params.page));
  if (params.pageSize) q.set("page_size", String(params.pageSize));
  const qs = q.toString();
  return get<QueryHistoryResponse>(`/api/history/queries${qs ? "?" + qs : ""}`);
}

export interface QueryHistoryDetailParams {
  ssid: number;
  tmId: number;
  ccnt: number;
  collectTime: string;
  queryId: string;
  planId: string;
  statKind: string;
}

export function getQueryHistoryDetail(params: QueryHistoryDetailParams) {
  const q = new URLSearchParams({
    ssid: String(params.ssid),
    tm_id: String(params.tmId),
    ccnt: String(params.ccnt),
    collect_time: params.collectTime,
    query_id: params.queryId,
    plan_id: params.planId,
  });
  if (params.statKind) q.set("stat_kind", params.statKind);
  return get<QueryHistoryDetailResponse>(`/api/history/query?${q.toString()}`);
}

export function getStorage() {
  return get<StorageOverviewResponse>("/api/storage");
}

export function getDatabaseTree() {
  return get<DatabaseTreeResponse>("/api/databases/tree");
}

export function getTableDetail(params: { database: string; schema: string; table: string }) {
  const q = new URLSearchParams(params);
  return get<TableDetailResponse>(`/api/databases/table?${q.toString()}`);
}

export function getRecommendations(refresh = false) {
  return get<RecommendationsResponse>(
    `/api/recommendations${refresh ? "?refresh=true" : ""}`,
  );
}

export function getConfigAdvisor() {
  return get<ConfigAdvisorReport>("/api/config-advisor");
}

export function getHostConfigAdvisor() {
  return get<HostConfigAdvisorReport>("/api/config-advisor/os");
}

export function getPXFOverview() {
  return get<PXFOverviewResponse>("/api/pxf");
}

export function getBackupHistory() {
  return get<BackupHistoryReport>("/api/backups");
}

export function getExtensions(databaseName?: string) {
  const q = databaseName ? `?database_name=${encodeURIComponent(databaseName)}` : "";
  return get<ExtensionsResponse>(`/api/extensions${q}`);
}

export function getDatabases() {
  return get<DatabasesResponse>("/api/databases");
}

// ─── Action endpoints ────────────────────────────────────────────

export function terminateSession(sessId: number, tmId?: number) {
  return post<TerminateResponse>("/api/action/terminate-session", {
    sess_id: sessId,
    tm_id: tmId ?? 0,
  });
}

export function terminateQuery(ssid: number, ccnt: number) {
  return post<TerminateResponse>("/api/action/terminate-query", {
    ssid,
    ccnt,
  });
}

export function terminateSessions(params: {
  database?: string;
  username?: string;
  queryId?: number;
}) {
  return post<TerminateResponses>("/api/action/terminate-sessions", {
    database: params.database ?? "",
    username: params.username ?? "",
    query_id: params.queryId ?? 0,
  });
}

export function moveQueryToResourceGroup(
  ssid: number,
  ccnt: number,
  resourceGroupName: string,
) {
  return post<{ status: string }>("/api/action/move-query-rsg", {
    ssid,
    ccnt,
    resource_group_name: resourceGroupName,
  });
}

// ─── Response types ──────────────────────────────────────────────
// These mirror the JSON output from the Go backend handlers.

export interface SessionKey {
  sessId: string; // int64 as string
  tmId: string;
}

export interface SessionInfo {
  // Session identification
  sessionKey: SessionKey;
  host: string;
  clusterId: string;
  collectTime: string;

  // pg_stat_activity fields
  pid: number;
  user: string;
  database: string;
  applicationName: string;
  clientAddr: string;
  clientHostname: string;
  clientPort: number;
  backendStart: string;
  xactStart: string;
  queryStart: string;
  stateChange: string;
  waitingReason: string;
  waiting: boolean;
  state: string;
  backendXid: string;
  backendXmin: string;
  rsgId: number;
  rsgName: string;
  rsgQueueDuration: string;
  blockedBySessId: number;
  waitMode: string;
  lockedItem: string;
  lockedMode: string;
  waitEventType: string;
  waitEvent: string;

  // Computed fields
  totalRunningTimeSeconds: number;

  // Running query info
  runningQuery: QueryKey | null;
  runningQueryStatus: string;
  runningQueryText: string;
  runningQueryLevel: number;
  runningQuerySlices: number;
  runningQueryError: string;
  blockedSessionLevel: number;

  // Running query detailed info
  runningQueryInfo: QueryDetailInfo | null;

  // Metrics
  totalMetrics: GPMetrics | null;
  lastMetrics: GPMetrics | null;
  queryMetrics: GPMetrics | null;

  // Aggregated metrics
  aggregatedMetrics: AggregatedMetrics | null;

  // Nested queries
  queries: QueryDesc[];
}

export interface QueryDesc {
  queryKey: QueryKey;
  queryText: string;
  queryStart: string;
  queryDurationSeconds: number;
  status: string;
}

export interface QueryKey {
  ssid: number;
  ccnt: number;
}

export interface QueryDetailInfo {
  generator: string;
  queryId: number;
  planId: number;
  queryText: string;
  planText: string;
  userName: string;
  databaseName: string;
  rsgname: string;
  analyzeText: string;
  submitTime: string;
  startTime: string;
  endTime: string;
}

export interface QueryInfo {
  queryKey: QueryKey;
  queryText: string;
  queryStart: string;
  queryDurationSeconds: number;
  status: string;
  sessionKey: SessionKey;
  user: string;
  database: string;
  rsgName: string;
  host: string;
  pid: number;
  state: string;
  waitEventType: string;
  waitEvent: string;
  runningQueryLevel: number;
  runningQuerySlices: number;
  runningQueryError: string;
  metrics: GPMetrics | null;

  // QueryStat fields
  clusterId: string;
  collectTime: string;
  statKind: string;
  startTime: string;
  endTime: string;
  completed: boolean;
  message: string;
  blockedBySessId: number;
  waitMode: string;
  lockedItem: string;
  lockedMode: string;
  sessionState: string;
  slices: number;

  // Detailed query info
  queryInfo: QueryDetailInfo | null;
  aggregatedMetrics: AggregatedMetrics | null;

  // Segment metrics
  segmentMetrics: SegmentMetricsInfo[];
}

export interface NetworkStat {
  totalBytes: number;
  tupleBytes: number;
  chunks: number;
}

export interface InterconnectStat {
  totalRecvQueueSize: number;
  recvQueueSizeCountingTime: number;
  totalCapacity: number;
  capacityCountingTime: number;
  totalBuffers: number;
  bufferCountingTime: number;
  activeConnectionsNum: number;
  retransmits: number;
  startupCachedPktNum: number;
  mismatchNum: number;
  crcErrors: number;
  sndPktNum: number;
  recvPktNum: number;
  disorderedPktNum: number;
  duplicatedPktNum: number;
  recvAckNum: number;
  statusQueryMsgNum: number;
}

export interface SystemStat {
  runningTimeSeconds: number;
  userTimeSeconds: number;
  kernelTimeSeconds: number;
  vsize: number;
  rss: number;
  vmPeakKb: number;
  rchar: number;
  wchar: number;
  syscr: number;
  syscw: number;
  readBytes: number;
  writeBytes: number;
  cancelledWriteBytes: number;
}

export interface Instrumentation {
  ntuples: number;
  nloops: number;
  tuplecount: number;
  firsttuple: number;
  startup: number;
  total: number;
  sharedBlksHit: number;
  sharedBlksRead: number;
  sharedBlksDirtied: number;
  sharedBlksWritten: number;
  localBlksHit: number;
  localBlksRead: number;
  localBlksDirtied: number;
  localBlksWritten: number;
  tempBlksRead: number;
  tempBlksWritten: number;
  blkReadTime: number;
  blkWriteTime: number;
  startupTime: number;
  inheritedCalls: number;
  inheritedTime: number;
  sent: NetworkStat | null;
  received: NetworkStat | null;
  interconnect: InterconnectStat | null;
}

export interface SpillInfo {
  fileCount: number;
  totalBytes: number;
}

export interface GPMetrics {
  // Summary fields
  cpuUsage: number;
  memoryUsage: number;
  diskRead: number;
  diskWrite: number;
  networkSent: number;
  networkReceived: number;

  // Detailed fields
  systemStat: SystemStat | null;
  instrumentation: Instrumentation | null;
  spill: SpillInfo | null;
}

export interface AggregatedMetrics {
  calls: number;
  minTime: number;
  maxTime: number;
  meanTime: number;
  stddevTime: number;
  totalTime: number;
}

export interface ProcIO {
  rchar: number;
  wchar: number;
  syscr: number;
  syscw: number;
  readBytes: number;
  writeBytes: number;
  cancelledWriteBytes: number;
}

export interface ProcSpill {
  size: number;
  files: number;
}

export interface RuntimeMetrics {
  utime: number;
  stime: number;
  vmPeak: number;
  vmRss: number;
  state: string;
  procIo: ProcIO | null;
  procSpill: ProcSpill | null;
}

export interface ProcStat {
  utime: number;
  stime: number;
  vsize: number;
  rss: number;
}

export interface ProcStatus {
  vmPeak: number;
  vmRss: number;
}

export interface GpPidProcInfo {
  gpSegmentId: string;
  sessId: string;
  pid: string;
  cmdline: string;
  state: string;
  procStat: ProcStat | null;
  procStatus: ProcStatus | null;
  procIo: ProcIO | null;
  procSpill: ProcSpill | null;
  ccnt: number;
  sliceId: string;
}

export interface PidProcInfoResponse {
  pidProcData: GpPidProcInfo[];
  nextPageToken: string;
}

export interface SkewInfo {
  skew: number;
  segindex: number;
}

export interface DataQuality {
  segmentsExpected: number;
  segmentsReceived: number;
  isPartial: boolean;
  freshnessMs: number;
}

export interface RuntimeMetricsCell {
  sliceId: number;
  segindex: number;
  runtimeMetrics: RuntimeMetrics | null;
}

export interface QueryRunningMetricsResponse {
  sliceId: number[];
  segindex: number[];
  runtimeMetrics: RuntimeMetricsCell[];
  skew: SkewInfo | null;
  dataQuality: DataQuality | null;
}

export interface QueryReplayTotal {
  cpuTicks: number;
  rssBytes: number;
  spillBytes: number;
  readBytes: number;
  writeBytes: number;
  cellCount: number;
}

export interface QueryReplayFrame {
  index?: number;
  time: string;
  /** Empty unless hasCells is true. */
  cells: RuntimeMetricsCell[];
  /** True when this response includes the frame's cells. */
  hasCells?: boolean;
  /** False for older frames that only keep totals (outside the detail window). */
  detailed?: boolean;
  dataQuality: DataQuality | null;
  total: QueryReplayTotal;
}

export interface QueryRuntimeReplayResponse {
  available: boolean;
  message?: string;
  queryKey: { ssid: number; ccnt: number };
  frames: QueryReplayFrame[];
  totalFrames?: number;
  cellsMode?: string;
  sliceIds: number[];
  segindexes: number[];
  firstSample?: string;
  lastSample?: string;
}

export interface SegmentKey {
  dbid: number;
  segindex: number;
}

export interface SegmentMetricsInfo {
  segmentKey: SegmentKey | null;
  clusterId: string;
  hostname: string;
  collectTime: string;
  queryStatus: string;
  startTime: string;
  endTime: string;
  metrics: GPMetrics | null;
}

export interface SessionStat {
  state: string;
  count: number;
}

export interface SessionsResponse {
  sessions: SessionInfo[];
  nextPageToken: string;
  totalCount: string;
}

export interface SessionResponse {
  session: SessionInfo;
}

export interface QueriesResponse {
  queries: QueryInfo[];
  nextPageToken: string;
  totalCount: string;
}

export interface QueryResponse {
  query: QueryInfo;
}

export interface SessionStatsResponse {
  stats: SessionStat[];
}

export interface LockQueryKey {
  ssid: number;
  ccnt: number;
}

export interface LockTreeNode {
  sessionId: number;
  tmId: number;
  pid: number;
  user: string;
  database: string;
  host: string;
  applicationName: string;
  state: string;
  blocked: boolean;
  blockedBySessId: number;
  blockedLevel: number;
  waitSeconds: number;
  waitMode: string;
  lockedItem: string;
  lockedMode: string;
  queryText: string;
  queryKey?: LockQueryKey;
  children: LockTreeNode[];
}

export interface LockDetail {
  database: string;
  segmentId: number;
  sessionId: number;
  pid: number;
  lockType: string;
  relation: string;
  schema: string;
  relationOid: string;
  mode: string;
  granted: boolean;
  transactionId: string;
  virtualXid: string;
  virtualTransaction: string;
}

export interface LocksResponse {
  summary: {
    blockedSessions: number;
    blockingChains: number;
    waitingLocks: number;
    totalLocks: number;
  };
  tree: LockTreeNode[];
  locks: LockDetail[];
}

export interface HistoryQuery {
  clusterId: string;
  hostname: string;
  ssid: number;
  tmId: number;
  ccnt: number;
  queryId: string;
  planId: string;
  user: string;
  database: string;
  rsgName: string;
  statKind: string;
  queryStatus: string;
  startTime: string;
  endTime: string;
  collectTime: string;
  completed: boolean;
  queryText: string;
  querySlices: number;
  calls: number;
  durationSeconds: number;
  totalRunningSeconds: number;
  totalRss: number;
  totalSpillTotalBytes: number;
  totalNtuples: number;
  totalNloops: number;
}

export interface QueryHistoryDetail extends HistoryQuery {
  planText: string;
  planJson: string;
  analyzeJson: string;
  templateQueryText: string;
  totalUserSeconds: number;
  totalKernelSeconds: number;
  totalVsize: number;
  totalVmPeakKb: number;
  totalReadBytes: number;
  totalWriteBytes: number;
  totalTupleCount: number;
  totalFirstTuple: number;
  totalStartup: number;
  totalSpillFileCount: number;
  totalSharedBlksHit: number;
  totalSharedBlksRead: number;
  totalTempBlksRead: number;
  totalTempBlksWritten: number;
  totalBlkReadTime: number;
  totalBlkWriteTime: number;
  minTime: number;
  maxTime: number;
  meanTime: number;
  stddevTime: number;
  totalTime: number;
  totalSentTotalBytes: number;
  totalReceiveTotalBytes: number;
  totalStartupTime: number;
  totalTotalCost: number;
}

export interface QueryHistoryResponse {
  available: boolean;
  message?: string;
  queries: HistoryQuery[];
  total: number;
  page: number;
  pageSize: number;
}

export interface QueryHistoryDetailResponse {
  query: QueryHistoryDetail;
}

export interface StorageDatabase {
  name: string;
  sizeBytes: number;
}

export interface StorageSchema {
  database: string;
  schema: string;
  tableBytes: number;
  indexBytes: number;
}

export interface StorageTable {
  database: string;
  schema: string;
  table: string;
  oid: number;
  tableBytes: number;
  indexBytes: number;
  dataBytes: number;
  toastBytes: number;
  additionalBytes: number;
}

export interface StorageSkewSegment {
  segmentId: number;
  rowCount: number;
  sizeBytes: number;
}

export interface StorageSkew {
  database: string;
  schema: string;
  table: string;
  oid: number;
  coefficient: number;
  segments: StorageSkewSegment[];
}

export interface StorageWorkfileSegment {
  segmentId: number;
  hostname: string;
  sizeBytes: number;
  numFiles: number;
}

export interface StorageWorkfileQuery {
  database: string;
  pid: number;
  ssid: number;
  ccnt: number;
  user: string;
  queryText: string;
  segmentId: number;
  sizeBytes: number;
  numFiles: number;
}

export interface HostFilesystem {
  mountPoint: string;
  device: string;
  fsType: string;
  totalBytes: number;
  usedBytes: number;
  freeBytes: number;
  availableBytes: number;
  usedPercent: number;
}

export interface HostFilesystemInfo {
  hostname: string;
  filesystems: HostFilesystem[];
}

export interface StorageOverviewResponse {
  databases: StorageDatabase[];
  schemas: StorageSchema[];
  tables: StorageTable[];
  skew: StorageSkew[];
  workfileSegments: StorageWorkfileSegment[];
  workfileQueries: StorageWorkfileQuery[];
  collectedAt: string;
  hostDisks: HostFilesystemInfo[];
  hostDisksError?: string;
}

export interface TableObjectNode {
  name: string;
  oid: number;
  relKind: string;
  isPartition: boolean;
}

export interface SchemaObjectNode {
  name: string;
  tables: TableObjectNode[];
}

export interface DatabaseObjectNode {
  name: string;
  schemas: SchemaObjectNode[];
}

export interface DatabaseTreeResponse {
  databases: DatabaseObjectNode[];
  collectedAt: string;
}

export interface TableColumn {
  position: number;
  name: string;
  dataType: string;
  notNull: boolean;
  defaultExpr: string;
}

export interface TableSegment {
  segmentId: number;
  hostname: string;
  rowCount: number;
  sizeBytes: number;
}

export interface TableIndex {
  oid: number;
  name: string;
  isUnique: boolean;
  isPrimary: boolean;
  isValid: boolean;
  definition: string;
  sizeBytes: number;
  scanCount: number;
  tuplesRead: number;
  tuplesFetched: number;
}

export interface TablePartition {
  oid: number;
  name: string;
  level: number;
  isLeaf: boolean;
  bound: string;
}

export interface TableDetail {
  database: string;
  schema: string;
  name: string;
  oid: number;
  owner: string;
  relKind: string;
  isPartition: boolean;
  relTuples: number;
  relPages: number;
  distribution: string;
  partitionKey: string;
  partitionBound: string;
  accessMethod: string;
  storageType: string;
  compression: string;
  columns: TableColumn[];
  ddl: string;
  tableBytes: number;
  indexBytes: number;
  dataBytes: number;
  toastBytes: number;
  additionalBytes: number;
  totalBytes: number;
  rowEstimate: number;
  deadTuples: number;
  lastVacuum: string | null;
  lastAutovacuum: string | null;
  lastAnalyze: string | null;
  lastAutoanalyze: string | null;
  bloatActualPages: number;
  bloatExpectedPages: number;
  bloatRatioPercent: number;
  bloatBytes: number;
  bloatDiagnosis: string;
  segments: TableSegment[];
  indexes: TableIndex[];
  partitions: TablePartition[];
}

export interface TableDetailResponse {
  table: TableDetail;
}

export interface RecommendationMeasurement {
  label: string;
  value: string;
}

export interface RecommendationItem {
  id: string;
  kind: string;
  severity: string;
  score: number;
  database: string;
  schema: string;
  table: string;
  oid: number;
  reason: string;
  measurements: RecommendationMeasurement[];
  suggestion: string;
  hint?: string;
}

export interface RecommendationThresholds {
  cacheTtl: number;
  vacuumMinDeadTuples: number;
  vacuumDeadTuplePercent: number;
  vacuumBloatPercent: number;
  vacuumAoInvisiblePercent: number;
  analyzeMinModifiedRows: number;
  analyzeModifiedPercent: number;
  analyzeNeverMinTableBytes: number;
  skewMinCoefficient: number;
  skewMinRows: number;
}

export interface RecommendationCounts {
  vacuum: number;
  analyze: number;
  skew: number;
}

export interface RecommendationsResponse {
  generatedAt: string;
  durationMs: number;
  scannedTables: number;
  thresholds: RecommendationThresholds;
  counts: RecommendationCounts;
  recommendations: RecommendationItem[];
  fromCache: boolean;
}

export interface ConfigAdvisorDetail {
  label: string;
  value: string;
}

export interface ConfigAdvisorCheck {
  id: string;
  setting: string;
  title: string;
  severity: string;
  current: string;
  recommended: string;
  reason: string;
  fix: string;
  docUrl: string;
  details: ConfigAdvisorDetail[] | null;
}

export interface ConfigAdvisorSummary {
  total: number;
  ok: number;
  info: number;
  warning: number;
  critical: number;
  unknown: number;
}

export interface ConfigMatrixColumn {
  name: string;
  label: string;
  unit: string;
}

export interface ConfigMatrixRow {
  host: string;
  role: string;
  segmentIds: number[];
  values: Record<string, string>;
}

export interface ConfigAdvisorMemoryBasis {
  hostname: string;
  memoryTotalBytes: number;
  swapTotalBytes: number;
  primarySegments: number;
  mirrorSegments: number;
  maxActingPrimaries: number;
  gpVmemGB: number;
  recommendedLimitMB: number;
}

export interface ConfigAdvisorReport {
  generatedAt: string;
  summary: ConfigAdvisorSummary;
  checks: ConfigAdvisorCheck[];
  matrixColumns: ConfigMatrixColumn[];
  matrixRows: ConfigMatrixRow[];
  memoryBasis: ConfigAdvisorMemoryBasis[];
  missingMemoryHosts?: string[];
}

export interface HostConfigAdvisorReport {
  generatedAt: string;
  summary: ConfigAdvisorSummary;
  checks: ConfigAdvisorCheck[];
  matrixColumns: ConfigMatrixColumn[];
  matrixRows: ConfigMatrixRow[];
  memoryBasis: ConfigAdvisorMemoryBasis[];
  hostCount: number;
}

export interface HostPXFStatus {
  hostname: string;
  reachable: boolean;
  status: string;
  version: string;
  apiVersion: string;
  buildTime: string;
  error?: string;
  jvmMemoryUsedBytes: number;
  processCpuUsage: number;
  processUptimeSeconds: number;
  metricCount: number;
  pxfMetricNames: string[] | null;
}

export interface PXFActivity {
  segmentId: number;
  sessionId: number;
  commandCount: number;
  xid: string;
  operation: string;
  user: string;
  server: string;
  profile: string;
  schemaName: string;
  tableName: string;
  dataSource: string;
  queryStart: string | null;
  pxfHost: string;
}

export interface PXFActivityReport {
  available: boolean;
  database?: string;
  extensionVersion?: string;
  activities: PXFActivity[];
  message?: string;
}

export interface PXFOverviewResponse {
  generatedAt: string;
  hosts: HostPXFStatus[];
  hostsError?: string;
  activity: PXFActivityReport;
}

export interface BackupRecord {
  timestamp: string;
  backupTime: string | null;
  endTime: string | null;
  status: string;
  database: string;
  backupType: string;
  backupVersion: string;
  databaseVersion: string;
  compressionType: string;
  compressed: boolean;
  plugin: string;
  pluginVersion: string;
  segmentCount: number;
  withStatistics: boolean;
  backupDir: string;
  dateDeleted: string;
  deleted: boolean;
  durationSeconds: number;
}

export interface BackupSummary {
  total: number;
  successful: number;
  failed: number;
  inProgress: number;
  deleted: number;
  lastSuccessAt: string | null;
}

export interface BackupHistoryReport {
  available: boolean;
  message?: string;
  historyFile?: string;
  generatedAt: string;
  summary: BackupSummary;
  backups: BackupRecord[];
}

export interface PgExtensionInfo {
  name: string;
  defaultVersion: string;
  installedVersion: string;
  comment: string;
}

export interface PgAvailableExtensionInfo {
  name: string;
  defaultVersion: string;
  comment: string;
}

export interface DatabaseExtensionsInfo {
  databaseName: string;
  extensions: PgExtensionInfo[];
  error?: string;
}

export interface ExtensionsResponse {
  databases: DatabaseExtensionsInfo[];
  available: PgAvailableExtensionInfo[];
  availableError?: string;
}

export interface DatabasesResponse {
  databases: string[];
}

export interface TerminateResponse {
  statusCode: string;
  statusText: string;
}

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

export function getHostsRunningQueries() {
  return get<HostsRunningQueriesResponse>("/api/hosts/running-queries");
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
  memoryUsage: number;
  memoryTotalBytes: number;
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

export function getMetricsTrend(params: { from?: string; to?: string } = {}) {
  const q = new URLSearchParams();
  if (params.from) q.set("from", params.from);
  if (params.to) q.set("to", params.to);
  const qs = q.toString();
  return get<MetricsTrendResponse>(`/api/metrics/trends${qs ? `?${qs}` : ""}`);
}

export function getHostRunningQueries(
  hostName: string,
  params: { pageSize?: number; pageToken?: string } = {},
) {
  const q = new URLSearchParams();
  if (params.pageSize) q.set("page_size", String(params.pageSize));
  if (params.pageToken) q.set("page_token", params.pageToken);
  const qs = q.toString();
  return get<HostRunningQueriesResponse>(
    `/api/hosts/${encodeURIComponent(hostName)}/running-queries${qs ? `?${qs}` : ""}`,
  );
}

export interface TerminateResponses {
  terminateResponse: TerminateResponse[];
}

export function getResourceManager() {
  return get<{ resourceManager: string }>("/api/resource-manager");
}

// ---------------------------------------------------------------------------
// Cluster Health
// ---------------------------------------------------------------------------

export interface SegmentInfo {
  dbid: number;
  content: number;
  role: string; // 'p' for primary, 'm' for mirror
  preferredRole: string;
  mode: string; // 'c' for synchronized, 'r' for not in sync
  status: string; // 'u' for up, 'd' for down
  port: number;
  hostname: string;
  address: string;
  datadir: string;
}

export interface ClusterHealthResponse {
  segments: SegmentInfo[];
}

export function getClusterHealth() {
  return get<ClusterHealthResponse>("/api/cluster/health");
}

export interface DatabaseInfo {
  system: string;
  version: string;
  postgresVersion: string;
  build?: string;
  platform?: string;
  raw: string;
}

export function getClusterInfo() {
  return get<DatabaseInfo>("/api/cluster/info");
}

export interface XIDAgeDatabase {
  database: string;
  xidAge: number;
  mxidAge: number;
  xidWraparoundPercent: number;
  mxidWraparoundPercent: number;
  wraparoundPercent: number;
  remaining: number;
}

export interface XIDAgeResponse {
  generatedAt: string;
  wraparoundLimit: number;
  maxXidAge: number;
  maxMxidAge: number;
  maxXidWraparoundPercent: number;
  maxMxidWraparoundPercent: number;
  maxWraparoundPercent: number;
  databases: XIDAgeDatabase[];
}

export function getClusterXIDAge() {
  return get<XIDAgeResponse>("/api/cluster/xid-age");
}

export interface ReplicationStream {
  content: number;
  primaryHost: string;
  mirrorHost: string;
  state: string;
  syncState: string;
  syncError: string;
  writeLagSeconds: number | null;
  flushLagSeconds: number | null;
  replayLagSeconds: number | null;
  sentLsn: string;
  writeLsn: string;
  flushLsn: string;
  replayLsn: string;
}

export interface ReplicationSummary {
  streams: number;
  streaming: number;
  synchronized: number;
  notSynchronized: number;
  maxReplayLagSeconds: number;
}

export interface ReplicationResponse {
  generatedAt: string;
  summary: ReplicationSummary;
  streams: ReplicationStream[];
}

export function getClusterReplication() {
  return get<ReplicationResponse>("/api/cluster/replication");
}

export interface VacuumProgressInfo {
  segmentId: number;
  pid: number;
  database: string;
  relation: string;
  phase: string;
  heapBlocksTotal: number;
  heapBlocksScanned: number;
  heapBlocksVacuumed: number;
  indexVacuumCount: number;
  maxDeadTuples: number;
  numDeadTuples: number;
}

export interface ClusterVacuumResponse {
  generatedAt: string;
  inProgress: number;
  autovacuumWorkers: number;
  progress: VacuumProgressInfo[];
  backlog: RecommendationItem[];
  backlogTotal: number;
  backlogFromCache: boolean;
  backlogError?: string;
}

export function getClusterVacuum(refresh = false) {
  return get<ClusterVacuumResponse>(
    `/api/cluster/vacuum${refresh ? "?refresh=true" : ""}`,
  );
}

// ---------------------------------------------------------------------------
// Configuration (pg_settings)
// ---------------------------------------------------------------------------

export interface GpSetting {
  name: string;
  setting: string;
  unit: string;
  category: string;
  short_desc: string;
  default_setting: string;
  source: string;
}

export interface ConfigurationResponse {
  settings: GpSetting[];
}

export function getConfiguration() {
  return get<ConfigurationResponse>("/api/configuration");
}

// ---------------------------------------------------------------------------
// Extension Management
// ---------------------------------------------------------------------------

export interface ExtensionConsistencyCheckResult {
  extensionName: string;
  isConsistent: boolean;
  checkStatus: "not_checked" | "consistent" | "inconsistent";
  versionsByHost: { [host: string]: string };
  inconsistentHosts: string[];
  databases: string[];
  requiresRestart: boolean;
  inPreloadLibs: boolean;
}

export interface ExtensionConsistencyResponse {
  checked: boolean;
  results: ExtensionConsistencyCheckResult[];
  summary: {
    totalExtensions: number;
    checkedCount: number;
    consistentCount: number;
    inconsistentCount: number;
    missingOnSomeHosts: number;
  };
}

export function getExtensionConsistency() {
  return get<ExtensionConsistencyResponse>("/api/extensions/consistency-check");
}

// ---------------------------------------------------------------------------
// Command Center settings (read-only)
// ---------------------------------------------------------------------------

export interface SettingsBuildInfo {
  version: string;
  revision?: string;
  buildTime?: string;
  goVersion: string;
  vcsModified: boolean;
}

export interface SettingsInstanceInfo {
  clusterId: string;
  role: string;
  uptimeSeconds: number;
  uiPort: number;
  grpcPort: number;
  csvPort: number;
  grpcListenAddress: string;
  csvListenAddress: string;
  build: SettingsBuildInfo;
}

export interface SettingsSecurityInfo {
  authEnabled: boolean;
  sessionTtlSeconds: number;
  adminRoles: string[];
  operatorRoles: string[];
  auditLogLimit: number;
  uiTlsEnabled: boolean;
  grpcTlsEnabled: boolean;
  grpcClientCertRequired: boolean;
  csvTlsEnabled: boolean;
}

export interface SettingsMonitoringInfo {
  procfsEnabled: boolean;
  procfsRefreshSeconds: number;
  procfsRetentionSeconds: number;
  sessionRefreshSeconds: number;
  queriesRefreshSeconds: number;
  alertsEnabled: boolean;
  alertEvaluationSeconds: number;
  alertHistoryLimit: number;
  alertRuleCount: number;
  enabledAlertRuleCount: number;
  workloadRulesEnabled: boolean;
  workloadRuleEvaluationSeconds: number;
  workloadRuleHistoryLimit: number;
  workloadRuleCount: number;
  workloadRuleEnabledCount: number;
  workloadRuleDryRunCount: number;
  workloadRuleEnforceCount: number;
}

export interface SettingsSQLEditorInfo {
  enabled: boolean;
  maxRows: number;
  statementTimeoutSeconds: number;
  historyLimit: number;
  allowedRoles: string[];
  writeRoles: string[];
}

export interface SettingsResponse {
  generatedAt: string;
  readOnly: boolean;
  instance: SettingsInstanceInfo;
  security: SettingsSecurityInfo;
  monitoring: SettingsMonitoringInfo;
  sqlEditor: SettingsSQLEditorInfo;
}

export function getSettings() {
  return get<SettingsResponse>("/api/settings");
}
