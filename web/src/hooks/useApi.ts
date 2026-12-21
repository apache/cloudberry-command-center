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


import { useState, useEffect, useCallback, useRef } from "react";
import { ApiError, isAbortError } from "../api/http";

/** HTTP statuses that will not fix themselves, so polling stops on them. */
const TERMINAL_STATUSES = new Set([400, 401, 403, 404, 410]);

export function isTerminalError(err: unknown): boolean {
  return err instanceof ApiError && TERMINAL_STATUSES.has(err.status);
}

export interface UseApiResult<T> {
  data: T | null;
  /** True only while the first request is in flight (nothing to show yet). */
  loading: boolean;
  /** True while a later request runs and older data is still shown. */
  refreshing: boolean;
  /** The last error. Kept until a request succeeds. */
  error: Error | null;
  refresh: () => void;
}

/**
 * Generic hook for fetching data from the API.
 *
 * - The fetcher gets an AbortSignal; the previous request is aborted when a
 *   new one starts and when the component unmounts.
 * - `pollIntervalMs` (a number, or a function of the current data) re-runs
 *   the fetcher after each finished request. Polling pauses while the tab is
 *   hidden and stops after a terminal error such as 404 until the next
 *   successful refresh.
 */
export function useApi<T>(
  fetcher: (signal: AbortSignal) => Promise<T>,
  deps: unknown[] = [],
  pollIntervalMs: number | ((data: T | null) => number) = 0,
): UseApiResult<T> {
  const [data, setData] = useState<T | null>(null);
  const [inFlight, setInFlight] = useState(true);
  const [hasLoaded, setHasLoaded] = useState(false);
  const [error, setError] = useState<Error | null>(null);
  const [pollStopped, setPollStopped] = useState(false);
  const requestIdRef = useRef(0);
  const controllerRef = useRef<AbortController | null>(null);

  const refresh = useCallback(() => {
    const requestId = ++requestIdRef.current;
    controllerRef.current?.abort();
    const controller = new AbortController();
    controllerRef.current = controller;
    setInFlight(true);
    fetcher(controller.signal)
      .then((response) => {
        if (requestId !== requestIdRef.current) return;
        setData(response);
        setHasLoaded(true);
        setError(null);
        setPollStopped(false);
      })
      .catch((err: unknown) => {
        if (requestId !== requestIdRef.current || isAbortError(err)) return;
        setError(err instanceof Error ? err : new Error(String(err)));
        if (isTerminalError(err)) setPollStopped(true);
      })
      .finally(() => {
        if (requestId === requestIdRef.current) {
          setInFlight(false);
        }
      });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, deps);

  useEffect(() => {
    refresh();
  }, [refresh]);

  useEffect(
    () => () => {
      requestIdRef.current++;
      controllerRef.current?.abort();
    },
    [],
  );

  const interval = typeof pollIntervalMs === "function" ? pollIntervalMs(data) : pollIntervalMs;

  useEffect(() => {
    if (interval <= 0 || inFlight || pollStopped) return;
    let waitingForVisible = false;
    const onVisible = () => {
      if (!document.hidden && waitingForVisible) {
        waitingForVisible = false;
        refresh();
      }
    };
    const timer = window.setTimeout(() => {
      if (typeof document !== "undefined" && document.hidden) {
        waitingForVisible = true;
        return;
      }
      refresh();
    }, interval);
    document.addEventListener("visibilitychange", onVisible);
    return () => {
      window.clearTimeout(timer);
      document.removeEventListener("visibilitychange", onVisible);
    };
  }, [interval, inFlight, pollStopped, refresh]);

  return {
    data,
    loading: inFlight && !hasLoaded,
    refreshing: inFlight && hasLoaded,
    error,
    refresh,
  };
}
