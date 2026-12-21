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


/**
 * Host memory usage from procfs host points.
 *
 * `memoryUsage` is the summed RSS of query processes, not host memory. Newer
 * agents also report `memoryAvailableBytes` (MemAvailable), which gives the
 * real host usage: total - available. Older agents report 0 there, so fall
 * back to the query RSS and say so in the UI.
 */

export type MemorySource = "host" | "query-rss" | "mixed";

export interface MemoryPoint {
  memoryUsage: number;
  memoryTotalBytes: number;
  memoryAvailableBytes?: number;
}

export interface MemoryUsage {
  usedBytes: number;
  totalBytes: number;
  /** 0..100 */
  percent: number;
  source: MemorySource;
}

function hasAvailable(point: MemoryPoint): boolean {
  const available = point.memoryAvailableBytes ?? 0;
  return available > 0 && available <= point.memoryTotalBytes;
}

/** Memory usage of one host, or null when the host has no memory total. */
export function hostMemoryUsage(point: MemoryPoint | null | undefined): MemoryUsage | null {
  if (!point || !(point.memoryTotalBytes > 0)) return null;
  const totalBytes = point.memoryTotalBytes;
  if (hasAvailable(point)) {
    const usedBytes = totalBytes - (point.memoryAvailableBytes ?? 0);
    return { usedBytes, totalBytes, percent: (usedBytes / totalBytes) * 100, source: "host" };
  }
  const usedBytes = Math.max(0, point.memoryUsage);
  return { usedBytes, totalBytes, percent: (usedBytes / totalBytes) * 100, source: "query-rss" };
}

/** Combined memory usage of several hosts (sum of used over sum of total). */
export function aggregateMemoryUsage(points: MemoryPoint[]): MemoryUsage | null {
  let usedBytes = 0;
  let totalBytes = 0;
  const sources = new Set<MemorySource>();
  for (const point of points) {
    const usage = hostMemoryUsage(point);
    if (!usage) continue;
    usedBytes += usage.usedBytes;
    totalBytes += usage.totalBytes;
    sources.add(usage.source);
  }
  if (totalBytes <= 0) return null;
  const source: MemorySource = sources.size > 1 ? "mixed" : (sources.values().next().value ?? "host");
  return { usedBytes, totalBytes, percent: (usedBytes / totalBytes) * 100, source };
}

/** The combined source of a series of points (ignoring missing ones). */
export function seriesMemorySource(points: Array<MemorySource | null | undefined>): MemorySource {
  const sources = new Set(points.filter((source): source is MemorySource => Boolean(source)));
  if (sources.size === 0) return "host";
  if (sources.size > 1 || sources.has("mixed")) return "mixed";
  return sources.has("query-rss") ? "query-rss" : "host";
}

/** Short explanation for tooltips. */
export function memorySourceHint(source: MemorySource): string {
  if (source === "host") return "Host memory used (total minus available)";
  if (source === "query-rss") return "Query process RSS: this agent does not report available host memory";
  return "Host memory used; query process RSS for hosts that do not report available memory";
}

/** Chart title for a memory series. */
export function memoryChartTitle(source: MemorySource): string {
  if (source === "host") return "Host memory used";
  if (source === "query-rss") return "Query process RSS / host memory";
  return "Host memory used (partly query RSS)";
}
