/*
 * Licensed to the Apache Software Foundation (ASF) under one or more
 * contributor license agreements. See the NOTICE file distributed
 * with this work for additional information regarding copyright
 * ownership. The ASF licenses this file to You under the Apache
 * License, Version 2.0 (the "License"); you may not use this file
 * except in compliance with the License. You may obtain a copy of
 * the License at
 *
 *    http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or
 * implied. See the License for the specific language governing
 * permissions and limitations under the License.
 */

import type { RunningHostInfo, SegmentInfo } from "./api/client";

export type HostAvailability = "up" | "degraded" | "down" | "unknown";

export interface HostTableRow extends RunningHostInfo {
  availability: HostAvailability;
  hasTelemetry: boolean;
  configuredSegments: number;
  downSegments: number;
}

function deriveAvailability(segments: SegmentInfo[]): HostAvailability {
  if (segments.length === 0) return "unknown";
  const down = segments.filter((segment) => segment.status === "d").length;
  if (down === segments.length) return "down";
  if (down > 0) return "degraded";
  return "up";
}

/**
 * Merge procfs telemetry rows with the authoritative segment-host list from
 * gp_segment_configuration. GetHostsRunningQueries only knows hosts that
 * currently have a primary segment (plus the coordinator), so a host that
 * loses all primaries after a failover disappears from that response even
 * though it is still a configured host. Keep such hosts visible as Down.
 */
export function mergeHostInventory(
  hosts: RunningHostInfo[],
  segments: SegmentInfo[],
): HostTableRow[] {
  const segmentsByHost = new Map<string, SegmentInfo[]>();
  const segmentHosts = new Set<string>();

  for (const segment of segments) {
    const current = segmentsByHost.get(segment.hostname) ?? [];
    current.push(segment);
    segmentsByHost.set(segment.hostname, current);
    if (segment.content >= 0) segmentHosts.add(segment.hostname);
  }

  const rows = new Map<string, HostTableRow>();
  for (const host of hosts) {
    const hostSegments = segmentsByHost.get(host.hostName) ?? [];
    rows.set(host.hostName, {
      ...host,
      availability: deriveAvailability(hostSegments),
      hasTelemetry: true,
      configuredSegments: hostSegments.filter((segment) => segment.content >= 0).length,
      downSegments: hostSegments.filter(
        (segment) => segment.content >= 0 && segment.status === "d",
      ).length,
    });
  }

  // Add configured segment hosts that have no procfs telemetry row. After a
  // failover these are the hosts whose primaries moved to a surviving mirror.
  for (const hostname of [...segmentHosts].sort()) {
    if (rows.has(hostname)) continue;
    const hostSegments = segmentsByHost.get(hostname) ?? [];
    const availability = deriveAvailability(hostSegments);
    rows.set(hostname, {
      hostName: hostname,
      segindex: [],
      activeQueries: 0,
      activeSlices: 0,
      cpuUsage: 0,
      memoryUsage: 0,
      diskUsage: 0,
      spillBytes: 0,
      skew: null,
      dataQuality: null,
      avg5: 0,
      diskReads: 0,
      diskWrites: 0,
      totalSessions: 0,
      availability: availability === "down" ? "down" : "unknown",
      hasTelemetry: false,
      configuredSegments: hostSegments.filter((segment) => segment.content >= 0).length,
      downSegments: hostSegments.filter(
        (segment) => segment.content >= 0 && segment.status === "d",
      ).length,
    });
  }

  return [...rows.values()].sort((a, b) => a.hostName.localeCompare(b.hostName));
}
