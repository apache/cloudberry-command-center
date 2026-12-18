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

import { Card, Col, Row, Statistic, Spin, Typography, Table } from "antd";
import type { ReactNode } from "react";
import { Link } from "react-router-dom";
import {
  UserOutlined,
  ThunderboltOutlined,
  PauseCircleOutlined,
  ClockCircleOutlined,
  LockOutlined,
} from "@ant-design/icons";
import { useApi } from "../hooks/useApi";
import { useLiveRefresh } from "../hooks/useLiveRefresh";
import { getSessionStats, getSessions, type SessionStat } from "../api/client";
import ErrorAlert from "../components/ErrorAlert";
import { ClusterTrendsPanel } from "../components/MetricTrendCharts";
import ClusterTopology from "../components/ClusterTopology";
import SessionStateBadge from "../components/SessionStateBadge";
import { useTheme } from "../contexts/ThemeContext";
import { getDashboardStateIcons } from "../theme";

const { Title } = Typography;

function useStateIcons(): Record<string, ReactNode> {
  const { mode } = useTheme();
  const colors = getDashboardStateIcons(mode);
  return {
    active: <ThunderboltOutlined style={{ color: colors.active }} />,
    idle: <PauseCircleOutlined style={{ color: colors.idle }} />,
    "idle in transaction": <ClockCircleOutlined style={{ color: colors["idle in transaction"] }} />,
    blocked: <LockOutlined style={{ color: colors.blocked }} />,
  };
}

function normalizeState(state: string): string {
  return state
    .toLowerCase()
    .replace(/session_status_/i, "")
    .replace(/_/g, " ");
}

export default function DashboardPage() {
  const stateIcons = useStateIcons();
  const stats = useApi(() => getSessionStats(), []);
  const recentSessions = useApi(
    () => getSessions({ pageSize: 10, sort: ["TOTAL_RUNNINGTIMESECONDS:DESC"] }),
    [],
  );
  useLiveRefresh(() => {
    stats.refresh();
    recentSessions.refresh();
  });

  const totalSessions =
    stats.data?.stats?.reduce((sum: number, s: SessionStat) => sum + (s.count ?? 0), 0) ?? 0;
  const blockedSessions =
    stats.data?.stats?.find((s) => normalizeState(s.state ?? "") === "blocked")?.count ?? 0;
  const otherStates =
    stats.data?.stats?.filter((s) => normalizeState(s.state ?? "") !== "blocked") ?? [];

  return (
    <div>
      <Title level={3}>Dashboard</Title>

      <ErrorAlert error={stats.error} />
      <ErrorAlert error={recentSessions.error} />

      <ClusterTopology />

      <ClusterTrendsPanel />

      {/* Session state summary cards */}
      <Spin spinning={stats.loading}>
        <Row gutter={[16, 16]} style={{ marginBottom: 24 }}>
          <Col xs={24} sm={12} md={6}>
            <Card>
              <Statistic
                title="Total Sessions"
                value={totalSessions}
                prefix={<UserOutlined />}
              />
            </Card>
          </Col>
          <Col xs={24} sm={12} md={6}>
            <Link to="/locks" style={{ color: "inherit", textDecoration: "none" }}>
              <Card hoverable>
                <Statistic
                  title="Blocked Sessions"
                  value={blockedSessions}
                  prefix={stateIcons.blocked}
                />
              </Card>
            </Link>
          </Col>
          {otherStates.map((s: SessionStat) => {
            const normalized = normalizeState(s.state ?? "");
            return (
              <Col xs={24} sm={12} md={6} key={s.state}>
                <Card>
                  <Statistic
                    title={normalized || s.state}
                    value={s.count ?? 0}
                    prefix={stateIcons[normalized ?? ""] ?? <UserOutlined />}
                  />
                </Card>
              </Col>
            );
          })}
        </Row>
      </Spin>

      {/* Recent long-running sessions */}
      <Card title="Top Sessions by Running Time" style={{ marginBottom: 24 }}>
        <Table
          loading={recentSessions.loading}
          dataSource={recentSessions.data?.sessions ?? []}
          rowKey={(r) => `${r.sessionKey?.sessId ?? ""}-${r.sessionKey?.tmId ?? ""}`}
          pagination={false}
          size="small"
          columns={[
            {
              title: "Session ID",
              dataIndex: ["sessionKey", "sessId"],
              render: (v: string) => <span className="mono">{v}</span>,
            },
            { title: "User", dataIndex: "user" },
            { title: "Database", dataIndex: "database" },
            { title: "Host", dataIndex: "host" },
            {
              title: "State",
              dataIndex: "state",
              render: (v: string) => <SessionStateBadge state={v ?? ""} />,
            },
            {
              title: "Running Time (s)",
              dataIndex: "totalRunningTimeSeconds",
              render: (v: number) => (v ?? 0).toFixed(1),
              sorter: (a, b) =>
                (a.totalRunningTimeSeconds ?? 0) - (b.totalRunningTimeSeconds ?? 0),
              defaultSortOrder: "descend",
            },
          ]}
        />
      </Card>
    </div>
  );
}
