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

import { ApiError } from "./api/http";
import type { CancelQueryResult } from "./api/types";

/** The part of antd's `message` that is used here. */
export interface Notifier {
  warning: (text: string) => unknown;
  error: (text: string) => unknown;
}

/**
 * Show why a query was not cancelled. HTTP 409 means the query has ended or
 * the session runs another one: reload the list, and let the user decide
 * again. Never retry here, a retry could cancel the wrong query.
 */
export function reportCancelError(err: unknown, refresh: () => void, notify: Notifier): void {
  if (err instanceof ApiError && err.status === 409) {
    notify.warning(err.message);
    refresh();
    return;
  }
  notify.error(`Failed: ${err instanceof Error ? err.message : String(err)}`);
}

/** Describe the outcome of a batch cancel in one line. */
export function summarizeCancelResults(results: CancelQueryResult[]): { ok: boolean; text: string } {
  const count = (status: CancelQueryResult["status"]) =>
    results.filter((result) => result.status === status).length;
  const parts = [`${count("cancelled")} cancelled`];
  if (count("changed")) parts.push(`${count("changed")} already ended or changed`);
  if (count("not_found")) parts.push(`${count("not_found")} without a session`);
  if (count("failed")) {
    const first = results.find((result) => result.status === "failed" && result.message);
    parts.push(`${count("failed")} failed${first ? ` (${first.message})` : ""}`);
  }
  return { ok: count("cancelled") === results.length, text: parts.join(", ") };
}
