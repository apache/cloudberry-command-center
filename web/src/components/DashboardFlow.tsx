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

import { useEffect, useMemo, useState, type ReactNode } from "react";
import { Link } from "react-router-dom";
import { Button, Card, Empty, Input, Pagination, Space, Spin, Tooltip, Typography } from "antd";
import {
  CloudServerOutlined,
  ClusterOutlined,
  LockOutlined,
  ReloadOutlined,
  SafetyCertificateOutlined,
} from "@ant-design/icons";
import type {
  LocksResponse,
  MetricsTrendFrame,
  MetricsTrendHostPoint,
  SegmentInfo,
  SessionStat,
} from "../api/client";
import ErrorAlert from "./ErrorAlert";
import SegmentHostTrends from "./SegmentHostTrends";
import { useTheme } from "../contexts/ThemeContext";
import { getColors } from "../theme";

const { Text } = Typography;
const SMALL_CLUSTER_HOST_LIMIT = 8;
const LARGE_CLUSTER_PAGE_SIZE = 12;

interface HostGroup {
  hostname: string;
  segments: SegmentInfo[];
  down: number;
  notSync: number;
}

interface DashboardFlowProps {
  segments: SegmentInfo[];
  frames: MetricsTrendFrame[];
  sessionStats: SessionStat[];
  locks?: LocksResponse | null;
  queueWaiters?: number | null;
  loading?: boolean;
  error?: Error | null;
  onRefresh?: () => void;
}

function roleCode(role: string): string {
  return role === "p" ? "P" : "M";
}

function roleLabel(role: string): string {
  return role === "p" ? "Primary" : "Mirror";
}

function statusLabel(status: string): string {
  return status === "u" ? "Up" : "Down";
}

function formatPercent(value: number): string {
  return `${value.toFixed(1)}%`;
}

function normalizeState(state: string): string {
  return state
    .toLowerCase()
    .replace(/session_status_/i, "")
    .replace(/_/g, " ");
}

function prettyState(state: string): string {
  if (!state) return "Unknown";
  return state.charAt(0).toUpperCase() + state.slice(1);
}

function SegmentTile({ segment }: { segment: SegmentInfo }) {
  const { mode } = useTheme();
  const colors = getColors(mode);
  const down = segment.status !== "u";
  const notSync = segment.content >= 0 && segment.mode !== "s";
  const accent = down ? colors.red : notSync ? colors.yellow : segment.role === "p" ? colors.primary : colors.mirror;
  const tint = down
    ? colors.bgCard
    : notSync
      ? colors.alertWarningBg
      : segment.role === "p"
        ? colors.primarySoft
        : colors.bgCard;
  const status = statusLabel(segment.status);
  const sync = segment.content < 0 ? "" : segment.mode === "s" ? "synchronized" : "not in sync";
  const detail = `content ${segment.content} · ${roleLabel(segment.role)} · ${status} · ${segment.hostname}:${segment.port}${sync ? ` · ${sync}` : ""}`;
  const subline = segment.role === "p" ? "primary" : segment.mode === "s" ? "mirror · sync" : "mirror · not synced";
  const borderColor = down || notSync ? accent : colors.border;

  return (
    <Tooltip title={detail}>
      <div
        className="dashboard-segment"
        style={{
          minWidth: 0,
          padding: "8px 10px",
          borderRadius: 6,
          border: `1px solid ${borderColor}`,
          background: tint,
        }}
      >
        <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 8 }}>
          <span style={{ fontFamily: "monospace", fontSize: 18, fontWeight: 700, color: accent, lineHeight: 1.2 }}>
            {roleCode(segment.role)}
            <span style={{ marginLeft: 3 }}>{segment.content}</span>
          </span>
          <span title={status} style={{ width: 8, height: 8, borderRadius: 8, background: accent, flexShrink: 0 }} />
        </div>
        <div style={{ marginTop: 2, color: colors.textSecondary, fontSize: 11 }}>
          {status} · :{segment.port}
        </div>
        <div style={{ color: down || notSync ? accent : colors.textSecondary, fontSize: 11 }}>
          {subline}
        </div>
      </div>
    </Tooltip>
  );
}

function HostNode({ host, metric }: { host: HostGroup; metric?: MetricsTrendHostPoint }) {
  const { mode } = useTheme();
  const colors = getColors(mode);
  const healthy = host.down === 0 && host.notSync === 0;
  const tone = host.down > 0 ? colors.red : host.notSync > 0 ? colors.yellow : colors.green;
  const statusText = host.down > 0 ? `${host.down} down` : host.notSync > 0 ? `${host.notSync} not in sync` : "Up";
  const primaryCount = host.segments.filter((segment) => segment.role === "p").length;
  const mirrorCount = host.segments.filter((segment) => segment.role === "m").length;
  const memoryPct = metric && metric.memoryTotalBytes > 0
    ? (metric.memoryUsage / metric.memoryTotalBytes) * 100
    : null;

  return (
    <div
      className="dashboard-host"
      style={{
        minWidth: 0,
        border: `1px solid ${healthy ? colors.border : tone}`,
        borderRadius: 8,
        padding: 12,
        background: colors.bgCode,
      }}
    >
      <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 8, marginBottom: 8 }}>
        <Space align="center" size={8} style={{ minWidth: 0 }}>
          <span
            style={{
              width: 28,
              height: 28,
              borderRadius: 6,
              background: colors.bgCard,
              display: "inline-flex",
              alignItems: "center",
              justifyContent: "center",
              color: colors.textSecondary,
              flexShrink: 0,
            }}
          >
            <CloudServerOutlined />
          </span>
          <span style={{ minWidth: 0 }}>
            <span className="mono" style={{ display: "block", fontWeight: 600, fontSize: 14, lineHeight: "18px" }}>
              {host.hostname}
            </span>
            <span style={{ display: "block", color: colors.textSecondary, fontSize: 11, lineHeight: "16px" }}>
              segment host
            </span>
          </span>
        </Space>
        <span style={{ display: "inline-flex", alignItems: "center", gap: 5, color: healthy ? colors.textSecondary : tone, fontSize: 11, flexShrink: 0 }}>
          <span style={{ width: 7, height: 7, borderRadius: 7, background: tone }} />
          {statusText}
        </span>
      </div>

      {metric && (
        <div className="dashboard-host-metrics">
          <span>CPU <b>{formatPercent(metric.cpuUsage)}</b></span>
          <span>Memory <b>{memoryPct === null ? "—" : formatPercent(memoryPct)}</b></span>
          <span>Active queries <b>{Math.round(metric.activeQueries).toLocaleString()}</b></span>
        </div>
      )}

      <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(92px, 1fr))", gap: 8 }}>
        {host.segments.map((segment) => <SegmentTile key={segment.dbid} segment={segment} />)}
      </div>

      <div style={{ display: "flex", alignItems: "center", gap: 12, marginTop: 10, color: colors.textSecondary, fontSize: 11 }}>
        <span style={{ display: "inline-flex", alignItems: "center", gap: 4 }}>
          <span style={{ width: 6, height: 6, borderRadius: 6, background: colors.primary }} />
          {primaryCount} primary
        </span>
        <span style={{ display: "inline-flex", alignItems: "center", gap: 4 }}>
          <span style={{ width: 6, height: 6, borderRadius: 6, background: colors.mirror }} />
          {mirrorCount} mirror
        </span>
        {host.notSync > 0 && <span style={{ color: colors.yellow }}>{host.notSync} not in sync</span>}
      </div>
    </div>
  );
}

function CoordinatorNode({ segment, standby, metric }: { segment: SegmentInfo; standby?: boolean; metric?: MetricsTrendHostPoint }) {
  const { mode } = useTheme();
  const colors = getColors(mode);
  const up = segment.status === "u";
  const tone = up ? (standby ? colors.textSecondary : colors.primary) : colors.red;
  const iconTint = standby ? colors.bgCode : colors.primarySoft;
  const Icon = standby ? SafetyCertificateOutlined : ClusterOutlined;
  const memoryPct = metric && metric.memoryTotalBytes > 0
    ? (metric.memoryUsage / metric.memoryTotalBytes) * 100
    : null;

  return (
    <div
      style={{
        padding: "10px 12px",
        border: `1px solid ${up ? colors.border : colors.red}`,
        borderLeft: `3px solid ${tone}`,
        borderRadius: 8,
        background: colors.bgCard,
      }}
    >
      <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 8 }}>
        <Space align="center" size={8} style={{ minWidth: 0 }}>
          <span
            style={{
              width: 30,
              height: 30,
              borderRadius: 6,
              background: iconTint,
              color: tone,
              display: "inline-flex",
              alignItems: "center",
              justifyContent: "center",
              flexShrink: 0,
            }}
          >
            <Icon />
          </span>
          <span style={{ minWidth: 0 }}>
            <span className="mono" style={{ display: "block", fontSize: 14, fontWeight: 600, lineHeight: "18px" }}>
              {segment.hostname}
            </span>
            <span style={{ display: "block", color: standby ? colors.textSecondary : colors.primary, fontSize: 11, lineHeight: "16px" }}>
              {standby ? "Standby coordinator" : "Coordinator"}
            </span>
          </span>
        </Space>
        <span title={statusLabel(segment.status)} style={{ width: 8, height: 8, borderRadius: 8, background: up ? colors.green : colors.red, flexShrink: 0 }} />
      </div>
      <div style={{ display: "flex", flexWrap: "wrap", alignItems: "center", columnGap: 8, rowGap: 2, marginTop: 8, color: colors.textSecondary, fontSize: 11 }}>
        <span style={{ color: up ? colors.textSecondary : colors.red }}>{statusLabel(segment.status)}</span>
        <span>port {segment.port}</span>
        {standby && <span>{segment.mode === "s" ? "synchronized" : "not in sync"}</span>}
        {metric && (
          <>
            <span>CPU {formatPercent(metric.cpuUsage)}</span>
            <span>Memory {memoryPct === null ? "—" : formatPercent(memoryPct)}</span>
          </>
        )}
      </div>
    </div>
  );
}

function LegendDot({ color }: { color: string }) {
  return <span style={{ width: 7, height: 7, borderRadius: 7, background: color, display: "inline-block" }} />;
}

function LayerHeader({
  title,
  subtitle,
  links,
}: {
  title: string;
  subtitle: string;
  links: ReactNode;
}) {
  return (
    <div className="dashboard-layer-head">
      <div style={{ minWidth: 0 }}>
        <span className="dashboard-layer-title">{title}</span>
        <span className="dashboard-layer-subtitle">{subtitle}</span>
      </div>
      <Space size={12} className="dashboard-layer-links">{links}</Space>
    </div>
  );
}

function Metric({
  label,
  value,
  hint,
  tone,
}: {
  label: string;
  value: string;
  hint?: string;
  tone?: string;
}) {
  return (
    <div className="dashboard-kpi">
      <div className="dashboard-kpi-label">{label}</div>
      <div className="dashboard-kpi-value" style={{ color: tone }}>{value}</div>
      {hint && <div className="dashboard-kpi-hint">{hint}</div>}
    </div>
  );
}

function SessionStateMix({ stats }: { stats: SessionStat[] }) {
  const { mode } = useTheme();
  const colors = getColors(mode);
  const merged = new Map<string, number>();
  for (const stat of stats) {
    const state = normalizeState(stat.state ?? "");
    merged.set(state, (merged.get(state) ?? 0) + (stat.count ?? 0));
  }
  const order = ["active", "blocked", "idle in transaction", "idle in transaction (aborted)", "idle", "background"];
  const states = Array.from(merged.entries())
    .map(([state, count]) => ({ state, count }))
    .sort((left, right) => {
      const leftIndex = order.indexOf(left.state);
      const rightIndex = order.indexOf(right.state);
      return (leftIndex < 0 ? 99 : leftIndex) - (rightIndex < 0 ? 99 : rightIndex);
    });
  const total = states.reduce((sum, item) => sum + item.count, 0);
  const toneFor = (state: string) => {
    if (state === "active") return colors.green;
    if (state === "blocked") return colors.red;
    if (state.startsWith("idle in transaction")) return colors.yellow;
    if (state === "idle") return colors.textSecondary;
    if (state === "background") return colors.mirror;
    return colors.borderActive;
  };

  if (total === 0) {
    return <div className="dashboard-session-empty">No sessions reported in the current snapshot.</div>;
  }

  return (
    <div className="dashboard-session-mix">
      <div className="dashboard-session-head">
        <span>Session states</span>
        <span className="dashboard-session-total">{total} sessions</span>
      </div>
      <div className="dashboard-session-bar" aria-label="Session state distribution">
        {states.filter((item) => item.count > 0).map((item) => (
          <span
            key={item.state}
            title={`${prettyState(item.state)}: ${item.count}`}
            style={{ flexGrow: item.count, background: toneFor(item.state) }}
          />
        ))}
      </div>
      <div className="dashboard-session-legend">
        {states.filter((item) => item.count > 0).map((item) => (
          <span key={item.state} className="dashboard-session-legend-item">
            <span style={{ width: 6, height: 6, borderRadius: 6, background: toneFor(item.state), display: "inline-block" }} />
            {prettyState(item.state)} <b>{item.count}</b>
          </span>
        ))}
      </div>
    </div>
  );
}

export default function DashboardFlow({
  segments,
  frames,
  sessionStats,
  locks,
  queueWaiters,
  loading = false,
  error = null,
  onRefresh,
}: DashboardFlowProps) {
  const { mode } = useTheme();
  const colors = getColors(mode);
  const [hostFilter, setHostFilter] = useState("");
  const [hostPage, setHostPage] = useState(1);

  const { coordinator, standby, hosts, downCount, notSyncCount, segmentCount } = useMemo(() => {
    const coordinator = segments.find((segment) => segment.content < 0 && segment.role === "p");
    const standby = segments.find((segment) => segment.content < 0 && segment.role === "m");
    const byHost = new Map<string, HostGroup>();
    for (const segment of segments) {
      if (segment.content < 0) continue;
      let group = byHost.get(segment.hostname);
      if (!group) {
        group = { hostname: segment.hostname, segments: [], down: 0, notSync: 0 };
        byHost.set(segment.hostname, group);
      }
      group.segments.push(segment);
      if (segment.status !== "u") group.down++;
      if (segment.mode !== "s") group.notSync++;
    }
    const hosts = Array.from(byHost.values());
    for (const host of hosts) {
      host.segments.sort((left, right) => left.content - right.content || left.role.localeCompare(right.role));
    }
    hosts.sort((left, right) => left.hostname.localeCompare(right.hostname));
    return {
      coordinator,
      standby,
      hosts,
      downCount: segments.filter((segment) => segment.status !== "u").length,
      notSyncCount: segments.filter((segment) => segment.content >= 0 && segment.mode !== "s").length,
      segmentCount: segments.filter((segment) => segment.content >= 0).length,
    };
  }, [segments]);

  const latestFrame = frames[frames.length - 1];
  const latestHostMetrics = useMemo(() => {
    const map = new Map<string, MetricsTrendHostPoint>();
    for (const host of latestFrame?.hosts ?? []) map.set(host.hostName, host);
    return map;
  }, [latestFrame]);

  const activeQueries = latestFrame?.cluster.activeQueries ?? null;
  const totalSessions = sessionStats.reduce((sum, stat) => sum + (stat.count ?? 0), 0);
  const activeSessions = sessionStats.find((stat) => normalizeState(stat.state ?? "") === "active")?.count ?? null;
  const blockedSessions = locks?.summary.blockedSessions ?? null;
  const waitingLocks = locks?.summary.waitingLocks ?? null;
  const blockingChains = locks?.summary.blockingChains ?? null;
  const totalLocks = locks?.summary.totalLocks ?? null;

  const coordinatorMetric = coordinator
    ? latestHostMetrics.get(coordinator.hostname) ??
      latestFrame?.hosts.find((host) => host.segindex.some((index) => index < 0))
    : latestFrame?.hosts.find((host) => host.segindex.some((index) => index < 0));
  const standbyMetric = standby ? latestHostMetrics.get(standby.hostname) : undefined;

  const isLargeCluster = hosts.length > SMALL_CLUSTER_HOST_LIMIT;
  const hostFilterText = hostFilter.trim().toLowerCase();
  const filteredHosts = useMemo(() => {
    if (!hostFilterText) return hosts;
    return hosts.filter(
      (host) =>
        host.hostname.toLowerCase().includes(hostFilterText) ||
        host.segments.some(
          (segment) =>
            String(segment.content) === hostFilterText ||
            `${roleCode(segment.role)}${segment.content}`.toLowerCase() === hostFilterText,
        ),
    );
  }, [hostFilterText, hosts]);
  const totalPages = Math.max(1, Math.ceil(filteredHosts.length / LARGE_CLUSTER_PAGE_SIZE));
  const safePage = Math.min(hostPage, totalPages);
  const visibleHosts = isLargeCluster
    ? filteredHosts.slice((safePage - 1) * LARGE_CLUSTER_PAGE_SIZE, safePage * LARGE_CLUSTER_PAGE_SIZE)
    : hosts;

  useEffect(() => {
    setHostPage(1);
  }, [hostFilter]);

  return (
    <Card
      className="dashboard-system-flow"
      style={{ marginBottom: 16 }}
      title={
        <Space size={8} align="center">
          <ClusterOutlined style={{ color: colors.primary }} />
          <span>System flow</span>
        </Space>
      }
      extra={
        <Space wrap size={[12, 4]}>
          <Text type="secondary" style={{ fontSize: 12 }}>
            {hosts.length} host{hosts.length === 1 ? "" : "s"} · {segmentCount} segment{segmentCount === 1 ? "" : "s"}
          </Text>
          <Button type="text" size="small" icon={<ReloadOutlined />} loading={loading} onClick={onRefresh}>
            Refresh
          </Button>
        </Space>
      }
    >
      <ErrorAlert error={error} />
      <Spin spinning={loading}>
        <div className="dashboard-flow">
          <section className="dashboard-flow-step">
            <span className="dashboard-flow-index">1</span>
            <div className="dashboard-flow-content">
              <LayerHeader
                title="Query requests"
                subtitle="What clients are asking the cluster to do"
                links={
                  <>
                    <Link to="/queries">Queries →</Link>
                    <Link to="/sessions">Sessions →</Link>
                  </>
                }
              />
              <div className="dashboard-kpi-grid">
                <Metric label="Active queries" value={activeQueries === null ? "—" : activeQueries.toLocaleString()} hint="currently executing" />
                <Metric
                  label="Active sessions"
                  value={activeSessions === null ? "—" : activeSessions.toLocaleString()}
                  hint={`${totalSessions.toLocaleString()} total sessions`}
                />
                <Metric
                  label="Blocked sessions"
                  value={blockedSessions === null ? "—" : blockedSessions.toLocaleString()}
                  hint={blockedSessions && blockedSessions > 0 ? "needs attention" : "no lock blocking"}
                  tone={blockedSessions && blockedSessions > 0 ? colors.red : undefined}
                />
                <Metric
                  label="Queue waiters"
                  value={queueWaiters === null || queueWaiters === undefined ? "—" : queueWaiters.toLocaleString()}
                  hint="resource queue waiters"
                />
              </div>
              <SessionStateMix stats={sessionStats} />
            </div>
          </section>

          <section className="dashboard-flow-step">
            <span className="dashboard-flow-index">2</span>
            <div className="dashboard-flow-content">
              <LayerHeader
                title="Coordinator"
                subtitle="Connection, planning and lock coordination"
                links={
                  <>
                    <Link to="/hosts">Hosts →</Link>
                    <Link to="/locks">Locks →</Link>
                  </>
                }
              />
              <div className="dashboard-coord-grid">
                <div className="dashboard-coord-nodes">
                  {coordinator ? (
                    <CoordinatorNode segment={coordinator} metric={coordinatorMetric} />
                  ) : (
                    <Text type="secondary">No coordinator reported</Text>
                  )}
                  {standby ? (
                    <CoordinatorNode segment={standby} standby metric={standbyMetric} />
                  ) : (
                    <Text type="secondary">No standby coordinator reported</Text>
                  )}
                </div>
                <div className="dashboard-lock-panel">
                  <div className="dashboard-lock-title"><LockOutlined /> Lock coordination</div>
                  <div className="dashboard-lock-grid">
                    <span><b>{blockedSessions === null ? "—" : blockedSessions}</b> blocked</span>
                    <span><b>{blockingChains === null ? "—" : blockingChains}</b> blocking chains</span>
                    <span><b>{waitingLocks === null ? "—" : waitingLocks}</b> waiting locks</span>
                    <span><b>{totalLocks === null ? "—" : totalLocks}</b> total locks</span>
                  </div>
                  <div style={{ color: blockedSessions === 0 && waitingLocks === 0 ? colors.green : colors.textSecondary, fontSize: 11 }}>
                    {blockedSessions === 0 && waitingLocks === 0 ? "No lock contention" : "Inspect locks for blocking details"}
                  </div>
                </div>
              </div>
            </div>
          </section>

          <section className="dashboard-flow-step">
            <span className="dashboard-flow-index">3</span>
            <div className="dashboard-flow-content">
              <LayerHeader
                title="Segment hosts"
                subtitle="Storage and execution workers"
                links={<><Link to="/cluster">Cluster details →</Link><Link to="/hosts">Hosts →</Link></>}
              />
              {hosts.length === 0 ? (
                <Empty description="No segment host data available" style={{ margin: "16px 0" }} />
              ) : (
                <>
                  <div className="dashboard-host-summary">
                    <span><LegendDot color={downCount > 0 ? colors.red : colors.green} /> {hosts.length - hosts.filter((host) => host.down > 0).length}/{hosts.length} hosts up</span>
                    <span><LegendDot color={notSyncCount > 0 ? colors.yellow : colors.green} /> {notSyncCount} not in sync</span>
                    <span className="dashboard-legend-sep">|</span>
                    <span>P primary</span>
                    <span>M mirror</span>
                  </div>
                  {isLargeCluster && (
                    <div className="dashboard-large-toolbar">
                      <Input
                        allowClear
                        placeholder="Filter host or segment (e.g. sdw1, P0)"
                        value={hostFilter}
                        onChange={(event) => setHostFilter(event.target.value)}
                        style={{ width: 300 }}
                      />
                      <Text type="secondary" style={{ fontSize: 12 }}>
                        Large-cluster view · {filteredHosts.length} of {hosts.length} hosts · {LARGE_CLUSTER_PAGE_SIZE} per page · topology links hidden
                      </Text>
                    </div>
                  )}
                  <div className={`dashboard-hosts-layout${isLargeCluster ? " dashboard-hosts-layout--large" : ""}`}>
                    <div className="dashboard-hosts-main">
                      {visibleHosts.length === 0 ? (
                        <Empty description="No host or segment matches the filter" style={{ margin: "24px 0" }} />
                      ) : (
                        <div className="dashboard-hosts-grid">
                          {visibleHosts.map((host) => (
                            <HostNode key={host.hostname} host={host} metric={latestHostMetrics.get(host.hostname)} />
                          ))}
                        </div>
                      )}
                      {isLargeCluster && filteredHosts.length > 0 && (
                        <div style={{ display: "flex", justifyContent: "flex-end", marginTop: 12 }}>
                          <Pagination
                            size="small"
                            current={safePage}
                            pageSize={LARGE_CLUSTER_PAGE_SIZE}
                            total={filteredHosts.length}
                            showSizeChanger={false}
                            onChange={setHostPage}
                            showTotal={(total, range) => `${range[0]}-${range[1]} of ${total} hosts`}
                          />
                        </div>
                      )}
                      <div className="dashboard-host-legend">
                        <span><LegendDot color={colors.primary} /> Primary</span>
                        <span><LegendDot color={colors.mirror} /> Mirror</span>
                        <span><LegendDot color={colors.yellow} /> Not in sync</span>
                        <span><LegendDot color={colors.red} /> Down</span>
                      </div>
                    </div>
                    <SegmentHostTrends frames={frames} />
                  </div>
                </>
              )}
            </div>
          </section>
        </div>
      </Spin>
    </Card>
  );
}
