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
import { useLiveRefresh } from "../hooks/useLiveRefresh";
import { useTimeRange } from "../contexts/TimeRangeContext";
import { getMetricsTrend, type MetricsTrendFrame } from "../api/client";
import ErrorAlert from "./ErrorAlert";

const { Text } = Typography;

const SERIES_COLORS: [string, string, string, string] = ["#4dd0e1", "#ffb74d", "#81c784", "#b39ddb"];

interface ChartSeries {
  name: string;
  color: string;
  values: Array<number | null>;
}

function formatBytes(value: number): string {
  if (value >= 1073741824) return `${(value / 1073741824).toFixed(2)} GB`;
  if (value >= 1048576) return `${(value / 1048576).toFixed(2)} MB`;
  if (value >= 1024) return `${(value / 1024).toFixed(2)} KB`;
  return `${value.toFixed(0)} B`;
}

function formatPercent(value: number): string {
  return `${value.toFixed(1)}%`;
}

function formatCount(value: number): string {
  return Math.round(value).toLocaleString();
}

function shortTime(value: string | undefined): string {
  if (!value) return "—";
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? value : date.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
}

function MetricLineChart({
  title,
  times,
  series,
  formatValue,
}: {
  title: string;
  times: string[];
  series: ChartSeries[];
  formatValue: (value: number) => string;
}) {
  const values = series.flatMap((item) => item.values).filter((value): value is number => value !== null);
  const max = Math.max(...values, 0);
  const scale = max > 0 ? max : 1;
  const width = 600;
  const height = 120;
  const pad = 6;
  const step = times.length > 1 ? (width - pad * 2) / (times.length - 1) : 0;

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
        aria-label={`${title} trend, maximum ${formatValue(max)}`}
        preserveAspectRatio="none"
      >
        <line x1={pad} x2={width - pad} y1={height - pad} y2={height - pad} stroke="#51606d" strokeWidth="1" />
        {series.map((item) => {
          const points = item.values
            .map((value, index) => {
              if (value === null) return null;
              const x = times.length > 1 ? pad + index * step : width / 2;
              const y = height - pad - (Math.max(0, value) / scale) * (height - pad * 2);
              return `${x.toFixed(1)},${y.toFixed(1)}`;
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
        <Text type="secondary" style={{ fontSize: 11 }}>max {formatValue(max)}</Text>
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
  const memoryPercent = frames.map((frame) =>
    frame.cluster.memoryTotalBytes > 0
      ? (frame.cluster.memoryUsedBytes / frame.cluster.memoryTotalBytes) * 100
      : 0,
  );
  const diskRead = trendSeries(frames, (frame) => frame.cluster.diskReadBytes);
  const diskWrite = trendSeries(frames, (frame) => frame.cluster.diskWriteBytes);
  return (
    <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(280px, 1fr))", gap: 12 }}>
      <MetricLineChart
        title="CPU usage"
        times={times}
        series={[
          { name: "avg", color: SERIES_COLORS[0], values: frames.map((frame) => frame.cluster.cpuUsageAvg) },
          { name: "max", color: SERIES_COLORS[1], values: frames.map((frame) => frame.cluster.cpuUsageMax) },
        ]}
        formatValue={formatPercent}
      />
      <MetricLineChart
        title="Host memory used"
        times={times}
        series={[{ name: "used", color: SERIES_COLORS[0], values: memoryPercent }]}
        formatValue={formatPercent}
      />
      <MetricLineChart
        title="Active queries"
        times={times}
        series={[{ name: "queries", color: SERIES_COLORS[2], values: frames.map((frame) => frame.cluster.activeQueries) }]}
        formatValue={formatCount}
      />
      <MetricLineChart
        title="Disk I/O per sample"
        times={times}
        series={[
          { name: "read", color: SERIES_COLORS[0], values: diskRead },
          { name: "write", color: SERIES_COLORS[1], values: diskWrite },
        ]}
        formatValue={formatBytes}
      />
      <MetricLineChart
        title="Query spill"
        times={times}
        series={[{ name: "spill", color: SERIES_COLORS[1], values: frames.map((frame) => frame.cluster.spillBytes) }]}
        formatValue={formatBytes}
      />
    </div>
  );
}

function HostTrendsContent({ frames, hostName }: { frames: MetricsTrendFrame[]; hostName: string }) {
  const points = frames.map((frame) => frame.hosts.find((host) => host.hostName === hostName));
  const times = frames.map((frame) => frame.time);
  const available = points.some((point) => point !== undefined);
  if (!available) return <Empty description={`No retained samples for ${hostName} in this window`} />;
  return (
    <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(280px, 1fr))", gap: 12 }}>
      <MetricLineChart
        title="CPU usage"
        times={times}
        series={[{ name: hostName, color: SERIES_COLORS[0], values: points.map((point) => point?.cpuUsage ?? null) }]}
        formatValue={formatPercent}
      />
      <MetricLineChart
        title="Host memory used"
        times={times}
        series={[
          {
            name: "used",
            color: SERIES_COLORS[0],
            values: points.map((point) =>
              point && point.memoryTotalBytes > 0 ? (point.memoryUsage / point.memoryTotalBytes) * 100 : null,
            ),
          },
        ]}
        formatValue={formatPercent}
      />
      <MetricLineChart
        title="Active queries / slices"
        times={times}
        series={[
          { name: "queries", color: SERIES_COLORS[0], values: points.map((point) => point?.activeQueries ?? null) },
          { name: "slices", color: SERIES_COLORS[2], values: points.map((point) => point?.activeSlices ?? null) },
        ]}
        formatValue={formatCount}
      />
      <MetricLineChart
        title="Disk I/O per sample"
        times={times}
        series={[
          { name: "read", color: SERIES_COLORS[0], values: points.map((point) => point?.diskReadBytes ?? null) },
          { name: "write", color: SERIES_COLORS[1], values: points.map((point) => point?.diskWriteBytes ?? null) },
        ]}
        formatValue={formatBytes}
      />
    </div>
  );
}

export function ClusterTrendsPanel() {
  const { range } = useTimeRange();
  const { data, loading, error, refresh } = useApi(
    () => getMetricsTrend({ from: range.from, to: range.to }),
    [range.from, range.to],
  );
  useLiveRefresh(refresh);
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
  const { data, loading, error, refresh } = useApi(
    () => getMetricsTrend({ from: range.from, to: range.to }),
    [range.from, range.to],
  );
  useLiveRefresh(refresh);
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
