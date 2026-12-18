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
    setStatus("connecting");
    const source = new EventSource("/api/events");
    source.onopen = () => setStatus("live");
    source.addEventListener("metrics", (event) => {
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
    source.onerror = () => setStatus("offline");
    return () => source.close();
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
