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

import { post, type RequestOptions } from "./http";
import type { CancelQueriesResponse, TerminateResponse, TerminateResponses } from "./types";

// ─── Action endpoints ────────────────────────────────────────────

export function terminateSession(sessId: number, tmId?: number, reason?: string, options: RequestOptions = {}) {
  return post<TerminateResponse>("/api/action/terminate-session", {
    sess_id: sessId,
    tm_id: tmId ?? 0,
    reason,
  }, options);
}

export function terminateQuery(ssid: number, ccnt: number, reason?: string, options: RequestOptions = {}) {
  return post<TerminateResponse>("/api/action/terminate-query", {
    ssid,
    ccnt,
    reason,
  }, options);
}

/** The server accepts at most this many queries in one terminateQueries call. */
export const MAX_BATCH_CANCEL = 100;

/** Cancel several queries. Resolves with one result per query, even if some failed. */
export function terminateQueries(
  queries: { ssid: number; ccnt: number }[],
  reason?: string,
  options: RequestOptions = {},
) {
  return post<CancelQueriesResponse>("/api/action/terminate-queries", { queries, reason }, options);
}

export function terminateSessions(params: {
  database?: string;
  username?: string;
  queryId?: number;
  reason?: string;
}, options: RequestOptions = {}) {
  return post<TerminateResponses>("/api/action/terminate-sessions", {
    database: params.database ?? "",
    username: params.username ?? "",
    query_id: params.queryId ?? 0,
    reason: params.reason,
  }, options);
}

export function moveQueryToResourceGroup(
  ssid: number,
  ccnt: number,
  resourceGroupName: string,
  options: RequestOptions = {},
) {
  return post<{ status: string }>("/api/action/move-query-rsg", {
    ssid,
    ccnt,
    resource_group_name: resourceGroupName,
  }, options);
}
