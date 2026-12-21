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

import { useEffect, useState } from "react";
import { Card, Empty, Select, Space, Spin, Typography } from "antd";
import { useApi } from "../hooks/useApi";
import { useTimeRange } from "../contexts/TimeRangeContext";
import { getMetricsTrend, type MetricsTrendFrame } from "../api/client";
import ErrorAlert from "./ErrorAlert";
import { formatBytes, formatPercent } from "../format";
import { aggregateMemoryUsage, hostMemoryUsage, memoryChartTitle, seriesMemorySource } from "../hostMemory";

const { Text } = Typography;

const SERIES_COLORS: [string, string, string, string] = ["#4dd0e1", "#ffb74d", "#81c784", "#b39ddb"];

interface ChartSeries {
  name: string;
  color: string;
  values: Array<number | null>;
}

function formatCount(value: number): string {
  return Math.round(value).toLocaleString();
}

function shortTime(value: string | undefined): string {
  if (!value) return "—";
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? value : date.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
}

type ScaleMode = "auto" | "percent" | "count" | "bytes";

function niceCeiling(value: number, minimum = 1): number {
  if (!Number.isFinite(value) || value <= 0) return minimum;
  const exponent = Math.floor(Math.log10(value));
  const fraction = value / 10 ** exponent;
  const nice = fraction <= 1 ? 1 : fraction <= 2 ? 2 : fraction <= 5 ? 5 : 10;
  return Math.max(nice * 10 ** exponent, minimum);
}

function compactBytes(value: number): string {
  if (value >= 1073741824) return `${Number((value / 1073741824).toFixed(1))}GB`;
  if (value >= 1048576) return `${Number((value / 1048576).toFixed(1))}MB`;
  if (value >= 1024) return `${Number((value / 1024).toFixed(1))}KB`;
  return `${Math.round(value)}B`;
}

function scaleMaximum(values: number[], scaleMode: ScaleMode): number {
  const rawMax = Math.max(...values, 0);
  if (scaleMode === "percent") return Math.max(100, rawMax);
  if (scaleMode === "bytes") return Math.max(1024, niceCeiling(rawMax * 1.15, 1024));
  if (scaleMode === "count") return Math.max(2, niceCeiling(rawMax * 1.15, 2));
  return rawMax > 0 ? rawMax : 1;
}

function scaleLabel(value: number, scaleMode: ScaleMode, fallback: (value: number) => string): string {
  if (scaleMode === "percent") return `${Math.round(value)}%`;
  if (scaleMode === "count") return Math.round(value).toLocaleString();
  if (scaleMode === "bytes") return compactBytes(value);
  return fallback(value);
}

function MetricLineChart({
  title,
  times,
  series,
  formatValue,
  scaleMode = "auto",
}: {
  title: string;
  times: string[];
  series: ChartSeries[];
  formatValue: (value: number) => string;
  scaleMode?: ScaleMode;
}) {
  const values = series.flatMap((item) => item.values).filter((value): value is number => value !== null);
  const scaleMax = scaleMaximum(values, scaleMode);
  const width = 600;
  const height = 120;
  const padY = 6;
  const left = 46;
  const right = 6;
  const plotHeight = height - padY * 2;
  const step = times.length > 1 ? (width - left - right) / (times.length - 1) : 0;
  const yFor = (value: number) =>
    height - padY - (Math.min(Math.max(value, 0), scaleMax) / scaleMax) * plotHeight;

  return (
    <Card size="small" style={{ height: "100%" }}>
      <div style={{ display: "flex", justifyContent: "space-between", gap: 8, marginBottom: 4 }}>
        <Text strong>{title}</Text>
        <Space wrap size={8}>
          {series.map((item) => {
            const latest = [...item.values].reverse().find((value) => value !== null);
            return (
              <Text key={item.name} style={{ fontSize: 12, color: "inherit" }}>
                <span
                  style={{
                    display: "inline-block",
                    width: 8,
                    height: 8,
                    borderRadius: 4,
                    background: item.color,
                    marginRight: 4,
                  }}
                />
                {item.name}: {latest === undefined ? "—" : formatValue(latest)}
              </Text>
            );
          })}
        </Space>
      </div>
      <svg
        viewBox={`0 0 ${width} ${height}`}
        width="100%"
        height={120}
        role="img"
        aria-label={`${title} trend, Y axis 0 to ${scaleLabel(scaleMax, scaleMode, formatValue)}`}
        preserveAspectRatio="none"
      >
        {[0, 0.5, 1].map((fraction) => {
          const y = padY + plotHeight * fraction;
          return (
            <g key={fraction}>
              <line
                x1={left}
                x2={width - right}
                y1={y}
                y2={y}
                stroke="var(--cc-border)"
                strokeWidth={1}
                strokeDasharray={fraction === 0.5 ? "2 3" : undefined}
                strokeOpacity={0.8}
                vectorEffect="non-scaling-stroke"
              />
              <text
                x={left - 5}
                y={y + 3}
                textAnchor="end"
                fontSize={10}
                fill="var(--cc-text-secondary)"
              >
                {scaleLabel(scaleMax * (1 - fraction), scaleMode, formatValue)}
              </text>
            </g>
          );
        })}
        {series.map((item) => {
          const points = item.values
            .map((value, index) => {
              if (value === null) return null;
              const x = times.length > 1 ? left + index * step : (left + width - right) / 2;
              return `${x.toFixed(1)},${yFor(value).toFixed(1)}`;
            })
            .filter((point): point is string => point !== null)
            .join(" ");
          return (
            <polyline
              key={item.name}
              points={points}
              fill="none"
              stroke={item.color}
              strokeWidth={2}
              vectorEffect="non-scaling-stroke"
              strokeLinejoin="round"
              strokeLinecap="round"
            />
          );
        })}
      </svg>
      <div style={{ display: "flex", justifyContent: "space-between", marginTop: 2 }}>
        <Text type="secondary" style={{ fontSize: 11 }}>{shortTime(times[0])}</Text>
        <Text type="secondary" style={{ fontSize: 11 }}>scale 0–{scaleLabel(scaleMax, scaleMode, formatValue)}</Text>
        <Text type="secondary" style={{ fontSize: 11 }}>{shortTime(times[times.length - 1])}</Text>
      </div>
    </Card>
  );
}

function trendSeries(frames: MetricsTrendFrame[], pick: (frame: MetricsTrendFrame) => number | null): Array<number | null> {
  return frames.map(pick);
}

function ClusterTrendsContent({ frames }: { frames: MetricsTrendFrame[] }) {
  const times = frames.map((frame) => frame.time);
  // cluster.memoryUsedBytes is query RSS; compute real host usage per host.
  const memoryUsage = frames.map((frame) => aggregateMemoryUsage(frame.hosts));
  const memoryPercent = memoryUsage.map((usage) => usage?.percent ?? null);
  const memorySource = seriesMemorySource(memoryUsage.map((usage) => usage?.source));
  const diskRead = trendSeries(frames, (frame) => frame.cluster.diskReadBytes);
  const diskWrite = trendSeries(frames, (frame) => frame.cluster.diskWriteBytes);
  return (
    <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(280px, 1fr))", gap: 12 }}>
      <MetricLineChart
        title="CPU usage"
        times={times}
        series={[
          { name: "avg", color: SERIES_COLORS[0], values: frames.map((frame) => frame.cluster.cpuUsageAvg * 100) },
          { name: "max", color: SERIES_COLORS[1], values: frames.map((frame) => frame.cluster.cpuUsageMax * 100) },
        ]}
        formatValue={formatPercent}
        scaleMode="percent"
      />
      <MetricLineChart
        title={memoryChartTitle(memorySource)}
        times={times}
        series={[{ name: "used", color: SERIES_COLORS[0], values: memoryPercent }]}
        formatValue={formatPercent}
        scaleMode="percent"
      />
      <MetricLineChart
        title="Active queries"
        times={times}
        series={[{ name: "queries", color: SERIES_COLORS[2], values: frames.map((frame) => frame.cluster.activeQueries) }]}
        formatValue={formatCount}
        scaleMode="count"
      />
      <MetricLineChart
        title="Disk I/O per sample"
        times={times}
        series={[
          { name: "read", color: SERIES_COLORS[0], values: diskRead },
          { name: "write", color: SERIES_COLORS[1], values: diskWrite },
        ]}
        formatValue={formatBytes}
        scaleMode="bytes"
      />
      <MetricLineChart
        title="Query spill"
        times={times}
        series={[{ name: "spill", color: SERIES_COLORS[1], values: frames.map((frame) => frame.cluster.spillBytes) }]}
        formatValue={formatBytes}
        scaleMode="bytes"
      />
    </div>
  );
}

function HostTrendsContent({ frames, hostName }: { frames: MetricsTrendFrame[]; hostName: string }) {
  const points = frames.map((frame) => frame.hosts.find((host) => host.hostName === hostName));
  const times = frames.map((frame) => frame.time);
  const available = points.some((point) => point !== undefined);
  const memoryUsage = points.map((point) => hostMemoryUsage(point));
  const memorySource = seriesMemorySource(memoryUsage.map((usage) => usage?.source));
  if (!available) return <Empty description={`No retained samples for ${hostName} in this window`} />;
  return (
    <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(280px, 1fr))", gap: 12 }}>
      <MetricLineChart
        title="CPU usage"
        times={times}
        series={[{ name: hostName, color: SERIES_COLORS[0], values: points.map((point) => (point ? point.cpuUsage * 100 : null)) }]}
        formatValue={formatPercent}
        scaleMode="percent"
      />
      <MetricLineChart
        title={memoryChartTitle(memorySource)}
        times={times}
        series={[{ name: "used", color: SERIES_COLORS[0], values: memoryUsage.map((usage) => usage?.percent ?? null) }]}
        formatValue={formatPercent}
        scaleMode="percent"
      />
      <MetricLineChart
        title="Active queries / slices"
        times={times}
        series={[
          { name: "queries", color: SERIES_COLORS[0], values: points.map((point) => point?.activeQueries ?? null) },
          { name: "slices", color: SERIES_COLORS[2], values: points.map((point) => point?.activeSlices ?? null) },
        ]}
        formatValue={formatCount}
        scaleMode="count"
      />
      <MetricLineChart
        title="Disk I/O per sample"
        times={times}
        series={[
          { name: "read", color: SERIES_COLORS[0], values: points.map((point) => point?.diskReadBytes ?? null) },
          { name: "write", color: SERIES_COLORS[1], values: points.map((point) => point?.diskWriteBytes ?? null) },
        ]}
        formatValue={formatBytes}
        scaleMode="bytes"
      />
    </div>
  );
}

export function ClusterTrendsPanel() {
  const { range } = useTimeRange();
  // Live updates move the time window, which changes the deps and refetches;
  // no extra live refresh here, or every event would fetch twice.
  const { data, loading, error } = useApi(
    (signal) => getMetricsTrend({ from: range.from, to: range.to }, { signal }),
    [range.from, range.to],
  );
  const frames = data?.frames ?? [];

  return (
    <Card
      title="Cluster trends"
      style={{ marginBottom: 24 }}
      extra={<Text type="secondary">{frames.length} retained snapshot{frames.length === 1 ? "" : "s"} · short in-memory window</Text>}
    >
      <ErrorAlert error={error} />
      <Spin spinning={loading && !data}>
        {frames.length === 0 ? (
          <Empty description="No retained procfs samples in this time range yet" />
        ) : (
          <ClusterTrendsContent frames={frames} />
        )}
      </Spin>
    </Card>
  );
}

export function HostTrendsPanel() {
  const { range } = useTimeRange();
  // Live updates move the time window, which changes the deps and refetches;
  // no extra live refresh here, or every event would fetch twice.
  const { data, loading, error } = useApi(
    (signal) => getMetricsTrend({ from: range.from, to: range.to }, { signal }),
    [range.from, range.to],
  );
  const frames = data?.frames ?? [];
  const hostNames = data?.hostNames ?? [];
  const [hostName, setHostName] = useState<string | undefined>();
  const selectedHost = hostName && hostNames.includes(hostName) ? hostName : hostNames[0];

  useEffect(() => {
    if (selectedHost && !hostName) setHostName(selectedHost);
  }, [hostName, selectedHost]);

  return (
    <Card
      title="Host trends"
      style={{ marginBottom: 16 }}
      extra={
        <Select
          aria-label="Trend host"
          value={selectedHost}
          onChange={setHostName}
          placeholder="Select host"
          options={hostNames.map((name) => ({ label: name, value: name }))}
          style={{ width: 160 }}
          disabled={hostNames.length === 0}
        />
      }
    >
      <ErrorAlert error={error} />
      <Spin spinning={loading && !data}>
        {frames.length === 0 || !selectedHost ? (
          <Empty description="No retained procfs samples in this time range yet" />
        ) : (
          <HostTrendsContent frames={frames} hostName={selectedHost} />
        )}
      </Spin>
    </Card>
  );
}
