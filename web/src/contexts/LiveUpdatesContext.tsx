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

import { createContext, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { useTimeRange } from "./TimeRangeContext";
import { getAuthMe } from "../api/auth";
import { ApiError } from "../api/http";

const BASE_RETRY_DELAY_MS = 1_000;
const MAX_RETRY_DELAY_MS = 30_000;

export type LiveConnectionStatus = "connecting" | "live" | "offline" | "paused";

interface LiveUpdatesContextValue {
  paused: boolean;
  status: LiveConnectionStatus;
  lastEventAt: string | null;
  revision: number;
  togglePaused: () => void;
}

const LiveUpdatesContext = createContext<LiveUpdatesContextValue | undefined>(undefined);

export function LiveUpdatesProvider({ children }: { children: ReactNode }) {
  const [paused, setPaused] = useState(false);
  const [status, setStatus] = useState<LiveConnectionStatus>("connecting");
  const [lastEventAt, setLastEventAt] = useState<string | null>(null);
  const [revision, setRevision] = useState(0);
  const { refreshWindow } = useTimeRange();
  const refreshWindowRef = useRef(refreshWindow);
  refreshWindowRef.current = refreshWindow;

  useEffect(() => {
    if (paused) {
      setStatus("paused");
      return;
    }
    let source: EventSource | null = null;
    let retryTimer: number | undefined;
    let attempt = 0;
    let disposed = false;

    const scheduleReconnect = () => {
      if (disposed) return;
      const delay = Math.min(MAX_RETRY_DELAY_MS, BASE_RETRY_DELAY_MS * 2 ** attempt);
      attempt++;
      retryTimer = window.setTimeout(connect, delay);
    };

    // EventSource retries on its own after a dropped connection, but gives up
    // for good when the server answers with an error status: 401 after the
    // session expired, or 502 from a proxy while the agent restarts. Check
    // the session first so an expired login shows the login page instead of
    // stale data marked offline; otherwise reconnect with backoff.
    const handleClosed = () => {
      getAuthMe()
        .then((response) => {
          if (disposed) return;
          if (response.enabled && !response.authenticated) {
            window.dispatchEvent(new Event("cc:unauthorized"));
            return;
          }
          scheduleReconnect();
        })
        .catch((err: unknown) => {
          if (disposed) return;
          if (err instanceof ApiError && err.status === 401) {
            window.dispatchEvent(new Event("cc:unauthorized"));
            return;
          }
          scheduleReconnect();
        });
    };

    function connect() {
      if (disposed) return;
      setStatus("connecting");
      const current = new EventSource("/api/events");
      source = current;
      current.onopen = () => {
        attempt = 0;
        setStatus("live");
      };
      current.addEventListener("metrics", (event) => {
        let eventTime: string | undefined;
        try {
          const data = JSON.parse((event as MessageEvent<string>).data) as { time?: string };
          eventTime = data.time;
        } catch {
          // Fall back to the client clock only if the event payload is malformed.
        }
        setLastEventAt(eventTime ?? new Date().toISOString());
        setRevision((value) => value + 1);
        // Use the server snapshot timestamp as the anchor. Client Date.now() can
        // be a few milliseconds behind the server and would exclude the new frame.
        const eventMs = eventTime ? new Date(eventTime).getTime() : Date.now();
        // Go timestamps carry nanoseconds; browser Date keeps milliseconds. Add
        // one second so the just-arrived frame is never just beyond the "to" bound.
        const anchor = Number.isNaN(eventMs) ? Date.now() : eventMs + 1000;
        refreshWindowRef.current(anchor);
        setStatus("live");
      });
      current.onerror = () => {
        setStatus("offline");
        if (current.readyState !== EventSource.CLOSED) return;
        current.close();
        if (source === current) source = null;
        handleClosed();
      };
    }

    connect();
    return () => {
      disposed = true;
      window.clearTimeout(retryTimer);
      source?.close();
    };
  }, [paused]);

  const value = useMemo<LiveUpdatesContextValue>(
    () => ({
      paused,
      status,
      lastEventAt,
      revision,
      togglePaused: () => setPaused((value) => !value),
    }),
    [lastEventAt, paused, revision, status],
  );

  return <LiveUpdatesContext.Provider value={value}>{children}</LiveUpdatesContext.Provider>;
}

export function useLiveUpdates(): LiveUpdatesContextValue {
  const context = useContext(LiveUpdatesContext);
  if (!context) {
    throw new Error("useLiveUpdates must be used inside LiveUpdatesProvider");
  }
  return context;
}
