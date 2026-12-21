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


import { describe, expect, it } from "vitest";
import { aggregateMemoryUsage, hostMemoryUsage, seriesMemorySource } from "./hostMemory";

const GiB = 1024 ** 3;

describe("hostMemoryUsage", () => {
  it("uses total minus available when the host reports it", () => {
    const usage = hostMemoryUsage({ memoryUsage: 1 * GiB, memoryTotalBytes: 16 * GiB, memoryAvailableBytes: 4 * GiB });
    expect(usage).toMatchObject({ usedBytes: 12 * GiB, source: "host" });
    expect(usage?.percent).toBeCloseTo(75);
  });

  it("falls back to query RSS when available memory is 0 or missing", () => {
    expect(hostMemoryUsage({ memoryUsage: 2 * GiB, memoryTotalBytes: 8 * GiB, memoryAvailableBytes: 0 })).toMatchObject({
      usedBytes: 2 * GiB,
      percent: 25,
      source: "query-rss",
    });
    expect(hostMemoryUsage({ memoryUsage: -5, memoryTotalBytes: 8 * GiB })?.usedBytes).toBe(0);
  });

  it("ignores an available value larger than the total", () => {
    expect(hostMemoryUsage({ memoryUsage: 1, memoryTotalBytes: 10, memoryAvailableBytes: 20 })?.source).toBe("query-rss");
  });

  it("returns null without a memory total", () => {
    expect(hostMemoryUsage({ memoryUsage: 1, memoryTotalBytes: 0 })).toBeNull();
    expect(hostMemoryUsage(undefined)).toBeNull();
  });
});

describe("aggregateMemoryUsage", () => {
  it("sums used and total across hosts", () => {
    const usage = aggregateMemoryUsage([
      { memoryUsage: 0, memoryTotalBytes: 10, memoryAvailableBytes: 5 },
      { memoryUsage: 0, memoryTotalBytes: 30, memoryAvailableBytes: 5 },
    ]);
    expect(usage).toMatchObject({ usedBytes: 30, totalBytes: 40, percent: 75, source: "host" });
  });

  it("marks mixed sources", () => {
    const usage = aggregateMemoryUsage([
      { memoryUsage: 0, memoryTotalBytes: 10, memoryAvailableBytes: 5 },
      { memoryUsage: 2, memoryTotalBytes: 10 },
    ]);
    expect(usage?.source).toBe("mixed");
    expect(seriesMemorySource([usage?.source, null])).toBe("mixed");
    expect(seriesMemorySource(["query-rss", undefined])).toBe("query-rss");
    expect(seriesMemorySource([])).toBe("host");
  });

  it("returns null when no host has a total", () => {
    expect(aggregateMemoryUsage([{ memoryUsage: 1, memoryTotalBytes: 0 }])).toBeNull();
  });
});
