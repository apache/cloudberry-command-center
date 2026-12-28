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
import {
  compareNullsFirst,
  formatBytes,
  formatDuration,
  formatDurationNs,
  formatFractionAsPercent,
  formatPercent,
  megabytesToBytes,
} from "./format";

describe("formatBytes", () => {
  it("formats whole bytes without decimals", () => {
    expect(formatBytes(0)).toBe("0 B");
    expect(formatBytes(512)).toBe("512 B");
    expect(formatBytes(1023)).toBe("1023 B");
  });

  it("rounds fractional bytes instead of printing an undefined unit", () => {
    expect(formatBytes(0.4)).toBe("0 B");
    expect(formatBytes(0.6)).toBe("1 B");
  });

  it("scales through binary units", () => {
    expect(formatBytes(1024)).toBe("1.00 KB");
    expect(formatBytes(1536)).toBe("1.50 KB");
    expect(formatBytes(5 * 1024 ** 2)).toBe("5.00 MB");
    expect(formatBytes(3 * 1024 ** 3)).toBe("3.00 GB");
    expect(formatBytes(2 * 1024 ** 4)).toBe("2.00 TB");
    expect(formatBytes(1024 ** 5)).toBe("1.00 PB");
  });

  it("keeps the sign of negative values", () => {
    expect(formatBytes(-2048)).toBe("-2.00 KB");
    expect(formatBytes(-10)).toBe("-10 B");
    expect(formatBytes(-0.2)).toBe("0 B");
  });

  it("honours the decimals option", () => {
    expect(formatBytes(1536, { decimals: 1 })).toBe("1.5 KB");
    expect(formatBytes(1536, { decimals: 0 })).toBe("2 KB");
  });

  it("shows a placeholder for missing values", () => {
    expect(formatBytes(null)).toBe("—");
    expect(formatBytes(undefined)).toBe("—");
    expect(formatBytes(Number.NaN)).toBe("—");
    expect(formatBytes(null, { empty: "n/a" })).toBe("n/a");
  });
});

describe("formatDuration", () => {
  it("formats seconds", () => {
    expect(formatDuration(0)).toBe("0s");
    expect(formatDuration(12.34)).toBe("12.3s");
    expect(formatDuration(0.25, { decimals: 2 })).toBe("0.25s");
  });

  it("formats minutes, hours and days", () => {
    expect(formatDuration(60)).toBe("1m");
    expect(formatDuration(90)).toBe("1m 30s");
    expect(formatDuration(3600)).toBe("1h");
    expect(formatDuration(3660)).toBe("1h 1m");
    expect(formatDuration(86400)).toBe("1d");
    expect(formatDuration(90061)).toBe("1d 1h");
  });

  it("shows a placeholder for missing or negative values", () => {
    expect(formatDuration(null)).toBe("—");
    expect(formatDuration(-1)).toBe("—");
    expect(formatDuration(Number.POSITIVE_INFINITY)).toBe("—");
  });
});

describe("formatDurationNs", () => {
  it("picks a readable unit", () => {
    expect(formatDurationNs(0)).toBe("0 ms");
    expect(formatDurationNs(500)).toBe("500 ns");
    expect(formatDurationNs(1500)).toBe("1.50 µs");
    expect(formatDurationNs(2.5e6)).toBe("2.50 ms");
    expect(formatDurationNs(3e9)).toBe("3.00 s");
  });
});

describe("percent formatters", () => {
  it("formats values that are already percentages", () => {
    expect(formatPercent(42.13)).toBe("42.1%");
    expect(formatPercent(100, 0)).toBe("100%");
    expect(formatPercent(null)).toBe("—");
  });

  it("formats fractions as percentages", () => {
    expect(formatFractionAsPercent(0.4213)).toBe("42.1%");
    expect(formatFractionAsPercent(1)).toBe("100.0%");
    expect(formatFractionAsPercent(undefined)).toBe("—");
  });
});

describe("compareNullsFirst", () => {
  it("sorts by value and puts missing values before zero", () => {
    expect([10, null, 2, 0].sort(compareNullsFirst)).toEqual([null, 0, 2, 10]);
    expect(compareNullsFirst(null, undefined)).toBe(0);
  });
});

describe("megabytesToBytes", () => {
  it("returns whole bytes", () => {
    expect(megabytesToBytes(1)).toBe(1048576);
    expect(megabytesToBytes(0.1)).toBe(104858);
  });
});
