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

/**
 * Shared display formatters. Keep every page on these helpers so the same
 * value reads the same way everywhere.
 */

const EMPTY = "—";

const BYTE_UNITS = ["B", "KB", "MB", "GB", "TB", "PB", "EB"] as const;

function isMissing(value: number | null | undefined): value is null | undefined {
  return value === null || value === undefined || !Number.isFinite(value);
}

function trimFixed(value: number, decimals: number): string {
  return String(Number(value.toFixed(decimals)));
}

export interface FormatBytesOptions {
  /** Digits after the decimal point for KB and above. Default 2. */
  decimals?: number;
  /** Text for null, undefined or non-finite input. Default "—". */
  empty?: string;
}

/**
 * Format a byte count with binary (1024) units, e.g. 1536 -> "1.50 KB".
 * Plain bytes are rounded to whole numbers, negative values keep their sign.
 */
export function formatBytes(value: number | null | undefined, options: FormatBytesOptions = {}): string {
  const { decimals = 2, empty = EMPTY } = options;
  if (isMissing(value)) return empty;
  const sign = value < 0 ? "-" : "";
  let abs = Math.abs(value);
  let unit = 0;
  while (abs >= 1024 && unit < BYTE_UNITS.length - 1) {
    abs /= 1024;
    unit++;
  }
  if (unit === 0) {
    const rounded = Math.round(abs);
    return `${rounded === 0 ? "" : sign}${rounded} B`;
  }
  return `${sign}${abs.toFixed(decimals)} ${BYTE_UNITS[unit]}`;
}

/**
 * Format a duration given in seconds, e.g. 90 -> "1m 30s", 7200 -> "2h",
 * 90061 -> "1d 1h". Values under a minute keep up to `decimals` digits.
 */
export function formatDuration(
  seconds: number | null | undefined,
  options: { decimals?: number; empty?: string } = {},
): string {
  const { decimals = 1, empty = EMPTY } = options;
  if (isMissing(seconds) || seconds < 0) return empty;
  if (seconds < 60) return `${trimFixed(seconds, decimals)}s`;
  const total = Math.round(seconds);
  const days = Math.floor(total / 86400);
  const hours = Math.floor((total % 86400) / 3600);
  const minutes = Math.floor((total % 3600) / 60);
  const secs = total % 60;
  const join = (big: number, bigUnit: string, small: number, smallUnit: string) =>
    small > 0 ? `${big}${bigUnit} ${small}${smallUnit}` : `${big}${bigUnit}`;
  if (days > 0) return join(days, "d", hours, "h");
  if (hours > 0) return join(hours, "h", minutes, "m");
  return join(minutes, "m", secs, "s");
}

/** Compare two numbers for a table sorter. Missing values are the smallest. */
export function compareNullsFirst(a: number | null | undefined, b: number | null | undefined): number {
  if (isMissing(a) || isMissing(b)) return Number(isMissing(b)) - Number(isMissing(a));
  return a - b;
}

/** Format a duration given in nanoseconds (Go time.Duration), e.g. 1.5e6 -> "1.50 ms". */
export function formatDurationNs(value: number | null | undefined): string {
  if (isMissing(value) || value === 0) return "0 ms";
  const abs = Math.abs(value);
  if (abs >= 1e9) return `${(value / 1e9).toFixed(2)} s`;
  if (abs >= 1e6) return `${(value / 1e6).toFixed(2)} ms`;
  if (abs >= 1e3) return `${(value / 1e3).toFixed(2)} µs`;
  return `${value.toFixed(0)} ns`;
}

/** Format a value that is already a percentage (0..100), e.g. 42.13 -> "42.1%". */
export function formatPercent(percent: number | null | undefined, decimals = 1): string {
  if (isMissing(percent)) return EMPTY;
  return `${percent.toFixed(decimals)}%`;
}

/** Format a fraction (0..1) as a percentage, e.g. 0.4213 -> "42.1%". */
export function formatFractionAsPercent(fraction: number | null | undefined, decimals = 1): string {
  if (isMissing(fraction)) return EMPTY;
  return formatPercent(fraction * 100, decimals);
}

/** Whole bytes for a size entered in MB. */
export function megabytesToBytes(megabytes: number): number {
  return Math.round(megabytes * 1024 * 1024);
}
