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

import { useEffect, useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { Alert, Button, Card, Empty, Input, Pagination, Space, Spin, Tag, Tooltip, Typography } from "antd";
import { ReloadOutlined } from "@ant-design/icons";
import { useApi } from "../hooks/useApi";
import { useLiveRefresh } from "../hooks/useLiveRefresh";
import { getClusterHealth, type SegmentInfo } from "../api/client";
import ErrorAlert from "./ErrorAlert";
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

function roleCode(role: string): string {
  return role === "p" ? "P" : "M";
}

function roleLabel(role: string): string {
  return role === "p" ? "Primary" : "Mirror";
}

function statusLabel(status: string): string {
  return status === "u" ? "Up" : "Down";
}

function isHealthy(segment: SegmentInfo): boolean {
  return segment.status === "u" && (segment.content < 0 || segment.mode === "s");
}

function SegmentChip({ segment }: { segment: SegmentInfo }) {
  const { mode } = useTheme();
  const colors = getColors(mode);
  const unhealthy = !isHealthy(segment);
  const status = statusLabel(segment.status);
  const sync = segment.content < 0 ? "" : segment.mode === "s" ? "synchronized" : "not in sync";
  const detail = `content ${segment.content} · ${roleLabel(segment.role)} · ${status} · ${segment.hostname}:${segment.port}${sync ? ` · ${sync}` : ""}`;
  const accent = unhealthy ? colors.red : segment.role === "p" ? colors.primary : "#9b7ede";
  const subline = segment.role === "p"
    ? "primary"
    : segment.mode === "s"
      ? "mirror · synced"
      : "mirror · not synced";

  return (
    <Tooltip title={detail}>
      <div
        style={{
          minWidth: 0,
          padding: "8px 10px",
          borderRadius: 6,
          border: `1px solid ${unhealthy ? colors.red : colors.border}`,
          borderLeft: `4px solid ${accent}`,
          background: colors.bgElevated,
        }}
      >
        <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 8 }}>
          <span style={{ fontFamily: "monospace", fontSize: 18, fontWeight: 700 }}>
            {roleCode(segment.role)}
            <span style={{ marginLeft: 3 }}>{segment.content}</span>
          </span>
          <span
            title={status}
            style={{
              width: 8,
              height: 8,
              borderRadius: 8,
              background: unhealthy ? colors.red : colors.green,
              flexShrink: 0,
            }}
          />
        </div>
        <div style={{ marginTop: 2, color: colors.textSecondary, fontSize: 11 }}>
          {status} · :{segment.port}
        </div>
        <div style={{ color: unhealthy ? colors.red : colors.textSecondary, fontSize: 11 }}>
          {subline}
        </div>
      </div>
    </Tooltip>
  );
}

function HostNode({ host }: { host: HostGroup }) {
  const { mode } = useTheme();
  const colors = getColors(mode);
  const healthy = host.down === 0 && host.notSync === 0;

  return (
    <div
      style={{
        border: `1px solid ${healthy ? colors.border : colors.red}`,
        borderTop: `3px solid ${healthy ? colors.green : colors.red}`,
        borderRadius: 8,
        padding: 12,
        background: colors.bgCode,
        minWidth: 0,
      }}
    >
      <Space direction="vertical" size={8} style={{ width: "100%" }}>
        <Space align="center" wrap size={[6, 4]}>
          <span style={{ width: 8, height: 8, borderRadius: 8, background: healthy ? colors.green : colors.red }} />
          <Text strong className="mono">{host.hostname}</Text>
          <Tag color="default">segment host</Tag>
        </Space>
        <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(92px, 1fr))", gap: 8 }}>
          {host.segments.map((segment) => (
            <SegmentChip key={segment.dbid} segment={segment} />
          ))}
        </div>
        <Text type="secondary" style={{ fontSize: 11 }}>
          {host.segments.filter((segment) => segment.role === "p").length} primary ·{" "}
          {host.segments.filter((segment) => segment.role === "m").length} mirror
          {host.notSync > 0 ? ` · ${host.notSync} not in sync` : ""}
        </Text>
      </Space>
    </div>
  );
}

function CoordinatorNode({
  segment,
  standby = false,
}: {
  segment: SegmentInfo;
  standby?: boolean;
}) {
  const { mode } = useTheme();
  const colors = getColors(mode);
  const up = segment.status === "u";
  return (
    <div
      style={{
        padding: "12px 18px",
        border: `1px solid ${up ? colors.border : colors.red}`,
        borderTop: `3px solid ${up ? colors.cyan : colors.red}`,
        borderRadius: 8,
        background: colors.bgCode,
        minWidth: 220,
      }}
    >
      <Space direction="vertical" size={4}>
        <Space size={8}>
          <span style={{ width: 8, height: 8, borderRadius: 8, background: up ? colors.green : colors.red }} />
          <Text strong className="mono">{segment.hostname}</Text>
          <Tag color={standby ? "purple" : "cyan"}>{standby ? "Standby coordinator" : "Coordinator"}</Tag>
        </Space>
        <Text type="secondary" style={{ fontSize: 11 }}>
          {statusLabel(segment.status)} · port {segment.port}
          {standby ? ` · ${segment.mode === "s" ? "synchronized" : "not in sync"}` : ""}
        </Text>
      </Space>
    </div>
  );
}

export default function ClusterTopology() {
  const { mode } = useTheme();
  const colors = getColors(mode);
  const clusterHealth = useApi(() => getClusterHealth(), []);
  useLiveRefresh(clusterHealth.refresh);
  const segments = clusterHealth.data?.segments ?? [];
  const [hostFilter, setHostFilter] = useState("");
  const [hostPage, setHostPage] = useState(1);

  const { coordinator, standby, hosts, downCount, notSyncCount } = useMemo(() => {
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
    };
  }, [segments]);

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

  if (!clusterHealth.loading && !clusterHealth.error && segments.length === 0) {
    return (
      <Card title="Cluster topology" style={{ marginBottom: 16 }}>
        <Empty description="No cluster topology data available" />
      </Card>
    );
  }

  const nodeWidth = Math.max(760, hosts.length * 210);
  return (
    <Card
      title="Cluster topology"
      style={{ marginBottom: 16 }}
      extra={
        <Space wrap>
          <Tag color={downCount > 0 ? "red" : "green"}>{downCount} down</Tag>
          <Tag color={notSyncCount > 0 ? "orange" : "green"}>{notSyncCount} not in sync</Tag>
          <Button size="small" icon={<ReloadOutlined />} loading={clusterHealth.loading} onClick={clusterHealth.refresh}>
            Refresh
          </Button>
          <Link to="/cluster">Cluster details →</Link>
        </Space>
      }
    >
      <ErrorAlert error={clusterHealth.error} />
      <Spin spinning={clusterHealth.loading && !clusterHealth.data}>
        {downCount > 0 && (
          <Alert
            type="error"
            showIcon
            style={{ marginBottom: 12 }}
            message={`${downCount} node${downCount === 1 ? "" : "s"} down`}
          />
        )}
        <div style={{ overflowX: "auto" }}>
          <div style={{ minWidth: isLargeCluster ? undefined : nodeWidth }}>
            <div style={{ display: "flex", justifyContent: "center", alignItems: "stretch", gap: 20, flexWrap: "wrap" }}>
              {coordinator && <CoordinatorNode segment={coordinator} />}
              {coordinator && standby && (
                <div style={{ display: "flex", alignItems: "center", minWidth: 60 }}>
                  <div style={{ flex: 1, borderTop: `1px dashed ${colors.borderActive}` }} />
                  <Text type="secondary" style={{ padding: "0 8px", fontSize: 11 }}>standby</Text>
                  <div style={{ flex: 1, borderTop: `1px dashed ${colors.borderActive}` }} />
                </div>
              )}
              {standby && <CoordinatorNode segment={standby} standby />}
            </div>

            {hosts.length > 0 && isLargeCluster && (
              <>
                <div style={{ display: "flex", alignItems: "center", gap: 12, flexWrap: "wrap", marginTop: 16 }}>
                  <Text strong>Segment hosts</Text>
                  <Input
                    allowClear
                    placeholder="Filter host or segment (e.g. sdw1, P0)"
                    value={hostFilter}
                    onChange={(event) => setHostFilter(event.target.value)}
                    style={{ width: 300 }}
                  />
                  <Text type="secondary" style={{ fontSize: 12 }}>
                    Large-cluster compact view · {filteredHosts.length} of {hosts.length} hosts ·{" "}
                    {LARGE_CLUSTER_PAGE_SIZE} per page
                  </Text>
                </div>
                {visibleHosts.length === 0 ? (
                  <Empty description="No host or segment matches the filter" style={{ margin: "24px 0" }} />
                ) : (
                  <div
                    style={{
                      display: "grid",
                      gridTemplateColumns: "repeat(auto-fit, minmax(300px, 1fr))",
                      gap: 16,
                      alignItems: "stretch",
                      marginTop: 12,
                    }}
                  >
                    {visibleHosts.map((host) => <HostNode key={host.hostname} host={host} />)}
                  </div>
                )}
                {filteredHosts.length > 0 && (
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
                <Text type="secondary" style={{ display: "block", marginTop: 8, fontSize: 11 }}>
                  Large cluster: the coordinator-to-host connector bus is hidden and hosts are paginated to keep the
                  diagram readable. Use Cluster details for the full segment table.
                </Text>
              </>
            )}

            {hosts.length > 0 && !isLargeCluster && (
              <>
                <svg
                  width="100%"
                  height="42"
                  viewBox="0 0 1000 42"
                  preserveAspectRatio="none"
                  aria-hidden="true"
                  style={{ display: "block" }}
                >
                  <line
                    x1="500"
                    y1="0"
                    x2="500"
                    y2="20"
                    stroke={colors.borderActive}
                    strokeWidth="1"
                    vectorEffect="non-scaling-stroke"
                  />
                  <line
                    x1={(0.5 / hosts.length) * 1000}
                    y1="20"
                    x2={((hosts.length - 0.5) / hosts.length) * 1000}
                    y2="20"
                    stroke={colors.borderActive}
                    strokeWidth="1"
                    vectorEffect="non-scaling-stroke"
                  />
                  {hosts.map((host, index) => (
                    <line
                      key={`edge-${host.hostname}`}
                      x1={((index + 0.5) / hosts.length) * 1000}
                      y1="20"
                      x2={((index + 0.5) / hosts.length) * 1000}
                      y2="42"
                      stroke={colors.borderActive}
                      strokeWidth="1"
                      vectorEffect="non-scaling-stroke"
                    />
                  ))}
                </svg>
                <div
                  style={{
                    display: "grid",
                    gridTemplateColumns: `repeat(${hosts.length}, minmax(160px, 1fr))`,
                    gap: 16,
                    alignItems: "stretch",
                  }}
                >
                  {visibleHosts.map((host) => <HostNode key={host.hostname} host={host} />)}
                </div>
              </>
            )}
          </div>
        </div>

        <Space wrap size={[12, 4]} style={{ marginTop: 12 }}>
          <Text type="secondary" style={{ fontSize: 11 }}>Legend:</Text>
          <Tag color="blue">P primary</Tag>
          <Tag color="purple">M mirror</Tag>
          <Tag color="red">down / not in sync</Tag>
          <Text type="secondary" style={{ fontSize: 11 }}>dashed link = standby coordinator</Text>
        </Space>
      </Spin>
    </Card>
  );
}
