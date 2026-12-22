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

import { afterEach, describe, expect, it, vi } from "vitest";
import { fetchExport } from "./exports";
import { ApiError } from "./http";
import { historyExportUrl, queriesExportUrl, sessionsExportUrl } from "./queries";

function stubFetch(response: Response) {
  vi.stubGlobal("fetch", vi.fn(async () => response));
}

async function firstByte(blob: Blob): Promise<number | undefined> {
  return new Uint8Array(await blob.arrayBuffer())[0];
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("fetchExport", () => {
  it("adds a byte order mark to CSV and reports truncation", async () => {
    stubFetch(
      new Response("a\n1\n", {
        headers: {
          "Content-Type": "text/csv; charset=utf-8",
          "Content-Disposition": 'attachment; filename="history-1.csv"',
          "X-Truncated": "true",
        },
      }),
    );
    const file = await fetchExport("/x");
    expect(file.filename).toBe("history-1.csv");
    expect(file.truncated).toBe(true);
    expect(await firstByte(file.blob)).toBe(0xef);
  });

  it("leaves JSON unchanged", async () => {
    stubFetch(new Response("{}", { headers: { "Content-Type": "application/json" } }));
    const file = await fetchExport("/x");
    expect(file.truncated).toBe(false);
    expect(await file.blob.text()).toBe("{}");
  });

  it("rejects an error response and an aborted download", async () => {
    stubFetch(new Response('{"error":"nope"}', { status: 503 }));
    await expect(fetchExport("/x")).rejects.toBeInstanceOf(ApiError);
    const aborted = new ReadableStream({
      start(controller) {
        controller.enqueue(new TextEncoder().encode("a\n"));
        controller.error(new TypeError("network error"));
      },
    });
    stubFetch(new Response(aborted, { headers: { "Content-Type": "text/csv" } }));
    await expect(fetchExport("/x")).rejects.toThrow("network error");
  });
});

describe("export URLs", () => {
  it("keep the filters and drop the page", () => {
    expect(queriesExportUrl({ pageSize: 50, pageToken: "51", filters: { activity: "queued" } }, "csv")).toBe(
      "/api/queries/export?activity=queued&format=csv",
    );
    expect(sessionsExportUrl({ pageSize: 50, showSystem: true, sort: ["PID:ASC"] }, "json")).toBe(
      "/api/sessions/export?show_system=true&sort=PID%3AASC&format=json",
    );
    expect(historyExportUrl({ user: "a", minCpuSec: 0, page: 2, pageSize: 20 }, "json")).toBe(
      "/api/history/export?user=a&min_cpu_sec=0&format=json",
    );
  });
});
