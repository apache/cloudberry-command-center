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

import { describe, expect, it } from "vitest";
import type { RegressionWindow } from "./api/client";
import { formatFactor, formatRunTime, metricChanges, planSummary } from "./regressions";

function runs(overrides: Partial<RegressionWindow> = {}): RegressionWindow {
  return { runs: 10, medianSeconds: 1, p95Seconds: 1, cpuSeconds: 1, spillBytes: 0, diskReadBytes: 0, rows: 1, ...overrides };
}

describe("formatters", () => {
  it("keeps short run times readable", () => {
    expect(formatRunTime(0)).toBe("0s");
    expect(formatRunTime(0.004325)).toBe("4.33ms");
    expect(formatRunTime(0.93)).toBe("930ms");
    expect(formatRunTime(1.234)).toBe("1.23s");
    expect(formatRunTime(12.34)).toBe("12.3s");
    expect(formatRunTime(90)).toBe("1m 30s");
  });

  it("rounds large factors", () => {
    expect(formatFactor(1.94)).toBe("1.9×");
    expect(formatFactor(2)).toBe("2×");
    expect(formatFactor(183.4)).toBe("183×");
  });
});

describe("metricChanges", () => {
  const change = (before: Partial<RegressionWindow>, now: Partial<RegressionWindow>, key: string) =>
    metricChanges({ baseline: runs(before), recent: runs(now) }).find((metric) => metric.key === key)?.change;

  it("compares the two windows", () => {
    expect(change({ medianSeconds: 2 }, { medianSeconds: 7 }, "medianSeconds")).toBe("3.5×");
    expect(change({ rows: 100 }, { rows: 103 }, "rows")).toBe("same");
    expect(change({ rows: 100 }, { rows: 1 }, "rows")).toBe("< 0.1×");
  });

  it("has no factor when one side is zero", () => {
    expect(change({ spillBytes: 0 }, { spillBytes: 4096 }, "spillBytes")).toBe("new");
    expect(change({ spillBytes: 4096 }, { spillBytes: 0 }, "spillBytes")).toBe("gone");
    expect(change({ spillBytes: 0 }, { spillBytes: 0 }, "spillBytes")).toBe("same");
  });
});

describe("planSummary", () => {
  it("states the plan change but no cause", () => {
    expect(planSummary({ planChanged: true, newPlanOnly: false, recent: runs() })).toMatch(/another plan/);
    expect(planSummary({ planChanged: false, newPlanOnly: false, recent: runs() })).toMatch(/does not tell which/);
    expect(planSummary({ planChanged: true, newPlanOnly: true, recent: runs({ runs: 1200 }) })).toMatch(/^1,200 recent runs/);
  });
});
