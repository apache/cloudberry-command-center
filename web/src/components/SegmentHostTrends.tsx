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

import { useMemo } from "react";
import { Empty } from "antd";
import type { MetricsTrendFrame } from "../api/client";
import { useTheme } from "../contexts/ThemeContext";
import { getColors } from "../theme";

interface SegmentTrendPoint {
  time: string;
  hostCount: number;
  cpuAvg: number | null;
  cpuMax: number | null;
  memoryPct: number | null;
  memoryTotal: number | null;
  activeQueries: number | null;
  activeSlices: number | null;
  diskRead: number | null;
  diskWrite: number | null;
  spill: number | null;
}

interface Series {
  name: string;
  color: string;
  values: Array<number | null>;
}

type ScaleMode = "percent" | "count" | "bytes";

function sum(values: number[]): number {
  return values.reduce((total, value) => total + value, 0);
}

function formatPercent(value: number | null): string {
  return value === null ? "—" : `${value.toFixed(1)}%`;
}

function formatCount(value: number | null): string {
  return value === null ? "—" : Math.round(value).toLocaleString();
}

function formatAxisBytes(value: number): string {
  if (value >= 1073741824) return `${Number((value / 1073741824).toFixed(1))}GB`;
  if (value >= 1048576) return `${Number((value / 1048576).toFixed(1))}MB`;
  if (value >= 1024) return `${Number((value / 1024).toFixed(1))}KB`;
  return `${Math.round(value)}B`;
}

function formatBytes(value: number | null): string {
  if (value === null) return "—";
  if (value >= 1073741824) return `${(value / 1073741824).toFixed(1)} GB`;
  if (value >= 1048576) return `${(value / 1048576).toFixed(1)} MB`;
  if (value >= 1024) return `${(value / 1024).toFixed(1)} KB`;
  return `${Math.round(value)} B`;
}

function formatCountTick(value: number): string {
  if (Number.isInteger(value)) return value.toLocaleString();
  return Number(value.toFixed(1)).toLocaleString();
}

function shortTime(value: string | undefined): string {
  if (!value) return "—";
  const date = new Date(value);
  return Number.isNaN(date.getTime())
    ? value
    : date.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", hour12: false });
}

function aggregateFrames(frames: MetricsTrendFrame[]): SegmentTrendPoint[] {
  return frames.map((frame) => {
    // segindex >= 0 identifies segment hosts. Coordinator host points have only -1.
    const hosts = frame.hosts.filter((host) => host.segindex.some((index) => index >= 0));
    if (hosts.length === 0) {
      return {
        time: frame.time,
        hostCount: 0,
        cpuAvg: null,
        cpuMax: null,
        memoryPct: null,
        memoryTotal: null,
        activeQueries: null,
        activeSlices: null,
        diskRead: null,
        diskWrite: null,
        spill: null,
      };
    }
    const memoryUsed = sum(hosts.map((host) => host.memoryUsage));
    const memoryTotal = sum(hosts.map((host) => host.memoryTotalBytes));
    // cpuUsage is a 0..1 busy fraction from the agent; charts plot percent.
    const cpuValues = hosts.map((host) => host.cpuUsage * 100);
    return {
      time: frame.time,
      hostCount: new Set(hosts.map((host) => host.hostName)).size,
      cpuAvg: sum(cpuValues) / cpuValues.length,
      cpuMax: Math.max(...cpuValues),
      memoryPct: memoryTotal > 0 ? (memoryUsed / memoryTotal) * 100 : null,
      memoryTotal: memoryTotal > 0 ? memoryTotal : null,
      activeQueries: sum(hosts.map((host) => host.activeQueries)),
      activeSlices: sum(hosts.map((host) => host.activeSlices)),
      diskRead: sum(hosts.map((host) => host.diskReadBytes)),
      diskWrite: sum(hosts.map((host) => host.diskWriteBytes)),
      spill: sum(hosts.map((host) => host.spillBytes)),
    };
  });
}

function latestValue(values: Array<number | null>): number | null {
  for (let index = values.length - 1; index >= 0; index--) {
    const value = values[index];
    if (value !== undefined && value !== null) return value;
  }
  return null;
}

function niceCeiling(value: number, minimum = 1): number {
  if (!Number.isFinite(value) || value <= 0) return minimum;
  const exponent = Math.floor(Math.log10(value));
  const fraction = value / 10 ** exponent;
  const nice = fraction <= 1 ? 1 : fraction <= 2 ? 2 : fraction <= 5 ? 5 : 10;
  return Math.max(nice * 10 ** exponent, minimum);
}

function buildScale(mode: ScaleMode, series: Series[]): { max: number; format: (value: number) => string } {
  const values = series.flatMap((item) => item.values).filter((value): value is number => value !== null);
  const rawMax = Math.max(...values, 0);
  if (mode === "percent") {
    return {
      max: Math.max(100, rawMax),
      format: (value) => `${Math.round(value)}%`,
    };
  }
  if (mode === "bytes") {
    return {
      max: Math.max(1024, niceCeiling(rawMax * 1.15, 1024)),
      format: formatAxisBytes,
    };
  }
  return {
    max: Math.max(2, niceCeiling(rawMax * 1.15, 2)),
    format: formatCountTick,
  };
}

function TrendChart({
  series,
  times,
  scale,
  baseline,
}: {
  series: Series[];
  times: string[];
  scale: { max: number; format: (value: number) => string };
  baseline: string;
}) {
  const allValues = series.flatMap((item) => item.values).filter((value): value is number => value !== null);
  if (allValues.length === 0) {
    return <div className="dashboard-trend-empty">No samples</div>;
  }
  const width = 300;
  const height = 86;
  const padX = 2;
  const padY = 3;
  const plotHeight = height - padY * 2;
  const step = times.length > 1 ? (width - padX * 2) / (times.length - 1) : 0;
  const yFor = (value: number) =>
    height - padY - (Math.min(Math.max(value, 0), scale.max) / scale.max) * plotHeight;

  return (
    <div className="dashboard-trend-chart">
      <div className="dashboard-trend-yaxis" aria-hidden="true">
        <span>{scale.format(scale.max)}</span>
        <span>{scale.format(scale.max / 2)}</span>
        <span>{scale.format(0)}</span>
      </div>
      <div className="dashboard-trend-plot">
        <svg
          className="dashboard-trend-svg"
          viewBox={`0 0 ${width} ${height}`}
          preserveAspectRatio="none"
          role="img"
          aria-label={`Trend with Y axis 0 to ${scale.format(scale.max)}`}
        >
          {[0, 0.5, 1].map((fraction) => {
            const y = padY + plotHeight * fraction;
            return (
              <line
                key={fraction}
                x1={padX}
                x2={width - padX}
                y1={y}
                y2={y}
                stroke={baseline}
                strokeWidth={1}
                strokeDasharray={fraction === 0.5 ? "2 3" : undefined}
                strokeOpacity={0.75}
                vectorEffect="non-scaling-stroke"
              />
            );
          })}
          {series.map((item) => {
            const points = item.values
              .map((value, index) => {
                if (value === null) return null;
                const x = times.length > 1 ? padX + index * step : width / 2;
                return `${x.toFixed(1)},${yFor(value).toFixed(1)}`;
              })
              .filter((point): point is string => point !== null);
            if (points.length < 2) return null;
            return (
              <polyline
                key={item.name}
                points={points.join(" ")}
                fill="none"
                stroke={item.color}
                strokeWidth={1.8}
                vectorEffect="non-scaling-stroke"
                strokeLinejoin="round"
                strokeLinecap="round"
              />
            );
          })}
          {series.map((item) => {
            const valid = item.values
              .map((value, index) => ({ value, index }))
              .filter((entry): entry is { value: number; index: number } => entry.value !== null);
            const last = valid[valid.length - 1];
            if (!last) return null;
            const x = times.length > 1 ? padX + last.index * step : width / 2;
            return (
              <circle
                key={`${item.name}-last`}
                cx={x}
                cy={yFor(last.value)}
                r={2.5}
                fill={item.color}
                stroke={baseline}
                strokeWidth={1}
                vectorEffect="non-scaling-stroke"
              />
            );
          })}
        </svg>
      </div>
    </div>
  );
}

function TrendTile({
  title,
  latest,
  subtext,
  series,
  times,
  scaleMode,
  baseline,
}: {
  title: string;
  latest: string;
  subtext?: string;
  series: Series[];
  times: string[];
  scaleMode: ScaleMode;
  baseline: string;
}) {
  const scale = buildScale(scaleMode, series);
  return (
    <div className="dashboard-trend-tile">
      <div className="dashboard-trend-head">
        <span className="dashboard-trend-title">{title}</span>
        <span className="dashboard-trend-latest">{latest}</span>
      </div>
      {subtext && <div className="dashboard-trend-subtext">{subtext}</div>}
      <TrendChart series={series} times={times} scale={scale} baseline={baseline} />
    </div>
  );
}

export default function SegmentHostTrends({ frames }: { frames: MetricsTrendFrame[] }) {
  const { mode } = useTheme();
  const colors = getColors(mode);
  const points = useMemo(() => aggregateFrames(frames), [frames]);
  const times = points.map((point) => point.time);
  const hostCount = points.reduce((count, point) => Math.max(count, point.hostCount), 0);
  const hasData = points.some((point) => point.cpuAvg !== null);

  const series = {
    cpuAvg: points.map((point) => point.cpuAvg),
    cpuMax: points.map((point) => point.cpuMax),
    memory: points.map((point) => point.memoryPct),
    queries: points.map((point) => point.activeQueries),
    slices: points.map((point) => point.activeSlices),
    diskRead: points.map((point) => point.diskRead),
    diskWrite: points.map((point) => point.diskWrite),
    spill: points.map((point) => point.spill),
  };

  return (
    <section className="dashboard-trends-panel" aria-label="Segment host trends">
      <div className="dashboard-trends-head">
        <div>
          <div className="dashboard-trends-title">Segment host trends</div>
          <div className="dashboard-trends-scope">
            {hostCount} segment host{hostCount === 1 ? "" : "s"} · coordinator excluded
          </div>
        </div>
        <span className="dashboard-trends-window">
          {times.length} snapshot{times.length === 1 ? "" : "s"}
          {times.length > 0 ? ` · ${shortTime(times[0])}–${shortTime(times[times.length - 1])}` : ""}
        </span>
      </div>

      {!hasData ? (
        <Empty
          image={Empty.PRESENTED_IMAGE_SIMPLE}
          description="No retained procfs samples for segment hosts in this time range yet"
          style={{ margin: "18px 0" }}
        />
      ) : (
        <div className="dashboard-trends-grid">
          <TrendTile
            title="CPU usage"
            latest={`avg ${formatPercent(latestValue(series.cpuAvg))}`}
            subtext={`max ${formatPercent(latestValue(series.cpuMax))}`}
            series={[
              { name: "avg", color: colors.primary, values: series.cpuAvg },
              { name: "max", color: colors.yellow, values: series.cpuMax },
            ]}
            times={times}
            scaleMode="percent"
            baseline={colors.border}
          />
          <TrendTile
            title="Host memory used"
            latest={formatPercent(latestValue(series.memory))}
            subtext={points[points.length - 1]?.memoryTotal ? `${formatBytes(points[points.length - 1]?.memoryTotal ?? null)} capacity` : undefined}
            series={[{ name: "used", color: colors.mirror, values: series.memory }]}
            times={times}
            scaleMode="percent"
            baseline={colors.border}
          />
          <TrendTile
            title="Active queries / slices"
            latest={`queries ${formatCount(latestValue(series.queries))}`}
            subtext={`slices ${formatCount(latestValue(series.slices))}`}
            series={[
              { name: "queries", color: colors.green, values: series.queries },
              { name: "slices", color: colors.primary, values: series.slices },
            ]}
            times={times}
            scaleMode="count"
            baseline={colors.border}
          />
          <TrendTile
            title="Disk I/O per sample"
            latest={`read ${formatBytes(latestValue(series.diskRead))}`}
            subtext={`write ${formatBytes(latestValue(series.diskWrite))}`}
            series={[
              { name: "read", color: colors.primary, values: series.diskRead },
              { name: "write", color: colors.mirror, values: series.diskWrite },
            ]}
            times={times}
            scaleMode="bytes"
            baseline={colors.border}
          />
          <TrendTile
            title="Query spill"
            latest={formatBytes(latestValue(series.spill))}
            subtext="latest sample"
            series={[{ name: "spill", color: colors.yellow, values: series.spill }]}
            times={times}
            scaleMode="bytes"
            baseline={colors.border}
          />
        </div>
      )}
    </section>
  );
}
