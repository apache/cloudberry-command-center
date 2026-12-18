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

import { createContext, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { useSearchParams } from "react-router-dom";
import {
  hasTimeRangeParams,
  parseTimeRangeParams,
  resolveTimeRange,
  sameTimeRangeSelection,
  writeTimeRangeParams,
  type ResolvedTimeRange,
  type TimeRangePreset,
  type TimeRangeSelection,
} from "../timeRange";

interface TimeRangeContextValue {
  range: ResolvedTimeRange;
  selection: TimeRangeSelection;
  setPreset: (preset: Exclude<TimeRangePreset, "custom">) => void;
  setCustomRange: (from: string, to: string) => void;
  refreshWindow: (at?: number) => void;
}

const TimeRangeContext = createContext<TimeRangeContextValue | undefined>(undefined);

export function TimeRangeProvider({ children }: { children: ReactNode }) {
  const [searchParams, setSearchParams] = useSearchParams();
  const [selection, setSelection] = useState<TimeRangeSelection>(() =>
    parseTimeRangeParams(searchParams),
  );
  const [anchor, setAnchor] = useState(() => Date.now());
  const searchKey = searchParams.toString();

  useEffect(() => {
    if (!hasTimeRangeParams(searchParams)) {
      const next = new URLSearchParams(searchParams);
      writeTimeRangeParams(next, selection);
      setSearchParams(next, { replace: true });
      return;
    }

    const parsed = parseTimeRangeParams(searchParams);
    if (!sameTimeRangeSelection(parsed, selection)) {
      setSelection(parsed);
      setAnchor(Date.now());
    }
    const normalized = new URLSearchParams(searchParams);
    writeTimeRangeParams(normalized, parsed);
    if (normalized.toString() !== searchKey) {
      setSearchParams(normalized, { replace: true });
    }
    // The URL is the source of truth for range changes made outside the selector
    // (for example browser back/forward or a shared bookmark).
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [searchKey]);

  useEffect(() => {
    if (selection.preset !== "live") {
      return;
    }
    // The live UI slice uses a 15-minute window that advances while selected.
    // A future SSE/WebSocket chart can use the same context without a new control.
    const timer = window.setInterval(() => setAnchor(Date.now()), 30_000);
    return () => window.clearInterval(timer);
  }, [selection.preset]);

  const value = useMemo<TimeRangeContextValue>(
    () => ({
      range: resolveTimeRange(selection, anchor),
      selection,
      setPreset: (preset) => {
        setSelection({ preset });
        setAnchor(Date.now());
        const next = new URLSearchParams(searchParams);
        writeTimeRangeParams(next, { preset });
        setSearchParams(next, { replace: true });
      },
      setCustomRange: (from, to) => {
        const fromDate = new Date(from);
        const toDate = new Date(to);
        if (
          Number.isNaN(fromDate.getTime()) ||
          Number.isNaN(toDate.getTime()) ||
          fromDate.getTime() >= toDate.getTime()
        ) {
          return;
        }
        const nextSelection: TimeRangeSelection = {
          preset: "custom",
          from: fromDate.toISOString(),
          to: toDate.toISOString(),
        };
        setSelection(nextSelection);
        setAnchor(Date.now());
        const next = new URLSearchParams(searchParams);
        writeTimeRangeParams(next, nextSelection);
        setSearchParams(next, { replace: true });
      },
      refreshWindow: (at) => setAnchor(at ?? Date.now()),
    }),
    [anchor, searchParams, selection, setSearchParams],
  );

  return <TimeRangeContext.Provider value={value}>{children}</TimeRangeContext.Provider>;
}

export function useTimeRange(): TimeRangeContextValue {
  const context = useContext(TimeRangeContext);
  if (!context) {
    throw new Error("useTimeRange must be used inside TimeRangeProvider");
  }
  return context;
}
