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

import { get, type RequestOptions } from "./http";
import type {
  DatabaseTreeResponse,
  DatabasesResponse,
  ExtensionsResponse,
  TableDetailResponse,
} from "./types";

export function getDatabaseTree(options: RequestOptions = {}) {
  return get<DatabaseTreeResponse>("/api/databases/tree", options);
}

export function getTableDetail(params: { database: string; schema: string; table: string }, options: RequestOptions = {}) {
  const q = new URLSearchParams(params);
  return get<TableDetailResponse>(`/api/databases/table?${q.toString()}`, options);
}

export function getExtensions(databaseName?: string, options: RequestOptions = {}) {
  const q = databaseName ? `?database_name=${encodeURIComponent(databaseName)}` : "";
  return get<ExtensionsResponse>(`/api/extensions${q}`, options);
}

export function getDatabases(options: RequestOptions = {}) {
  return get<DatabasesResponse>("/api/databases", options);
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

export function getExtensionConsistency(options: RequestOptions = {}) {
  return get<ExtensionConsistencyResponse>("/api/extensions/consistency-check", options);
}
