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

import type { QueryRegression, RegressionWindow } from "./api/client";
import { formatBytes, formatDuration } from "./format";

/** Keeps run times of a few milliseconds apart from zero. */
export function formatRunTime(seconds: number): string {
  if (seconds > 0 && seconds < 1) return `${Number((seconds * 1000).toPrecision(3))}ms`;
  return formatDuration(seconds, { decimals: seconds < 10 ? 2 : 1 });
}

export function formatFactor(factor: number): string {
  return `${factor >= 100 ? Math.round(factor) : Number(factor.toFixed(1))}×`;
}

export interface MetricChange {
  key: string;
  label: string;
  before: string;
  now: string;
  change: string;
}

const count = (value: number) => value.toLocaleString("en-US", { maximumFractionDigits: 1 });

const metrics: { key: keyof RegressionWindow; label: string; format: (value: number) => string }[] = [
  { key: "medianSeconds", label: "Median run time", format: formatRunTime },
  { key: "p95Seconds", label: "95th percentile", format: formatRunTime },
  { key: "cpuSeconds", label: "CPU time, all segments", format: formatRunTime },
  { key: "rows", label: "Rows returned", format: count },
  { key: "diskReadBytes", label: "Read from disk", format: formatBytes },
  { key: "spillBytes", label: "Spilled to disk", format: formatBytes },
];

/** What the archive knows about the runs of both windows, side by side. */
export function metricChanges(query: Pick<QueryRegression, "baseline" | "recent">): MetricChange[] {
  return metrics.map(({ key, label, format }) => {
    const before = query.baseline[key];
    const now = query.recent[key];
    let change = "same";
    if (before === 0 && now > 0) change = "new";
    else if (before > 0 && now === 0) change = "gone";
    else if (before > 0 && Math.abs(now / before - 1) >= 0.05) change = formatFactor(now / before);
    if (change === "0×") change = "< 0.1×";
    return { key, label, before: format(before), now: format(now), change };
  });
}

/** One sentence that states what is known, without naming a cause. */
export function planSummary(query: Pick<QueryRegression, "planChanged" | "newPlanOnly" | "recent">): string {
  if (query.newPlanOnly) {
    return `${count(query.recent.runs)} recent runs used a plan that did not occur before, and those runs are slower. The other recent runs are not, so the figures below cover only the runs with the new plan.`;
  }
  if (query.planChanged) return "The query is slower, and most runs now use another plan.";
  return "The query is slower, but most runs still use the same plan. More data, a busier cluster or a lock during execution are possible reasons; the archive does not tell which.";
}
