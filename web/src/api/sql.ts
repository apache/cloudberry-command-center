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

import { get, post, type RequestOptions } from "./http";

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

export function getSqlMeta(options: RequestOptions = {}) {
  return get<SqlMeta>("/api/sql/meta", options);
}

export function getSqlHistory(options: RequestOptions = {}) {
  return get<SqlHistoryResponse>("/api/sql/history", options);
}

export function executeSql(request: SqlExecuteRequest, options: RequestOptions = {}) {
  return post<SqlExecuteResult>("/api/sql/execute", request, options);
}
