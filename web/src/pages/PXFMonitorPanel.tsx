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

import { Alert, Button, Card, Col, Empty, Row, Space, Spin, Statistic, Table, Tag, Typography } from "antd";
import { ReloadOutlined } from "@ant-design/icons";
import { Link } from "react-router-dom";
import { useApi } from "../hooks/useApi";
import { getPXFOverview, type HostPXFStatus, type PXFActivity } from "../api/client";
import ErrorAlert from "../components/ErrorAlert";

const { Title, Text } = Typography;

function formatBytes(value?: number | null): string {
  if (!value) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB"];
  const index = Math.min(Math.floor(Math.log(value) / Math.log(1024)), units.length - 1);
  return `${(value / Math.pow(1024, index)).toFixed(2)} ${units[index]}`;
}

function formatDuration(seconds?: number): string {
  if (!seconds || seconds < 0) return "—";
  const days = Math.floor(seconds / 86400);
  const hours = Math.floor((seconds % 86400) / 3600);
  const minutes = Math.floor((seconds % 3600) / 60);
  if (days > 0) return `${days}d ${hours}h`;
  if (hours > 0) return `${hours}h ${minutes}m`;
  if (minutes > 0) return `${minutes}m ${Math.floor(seconds % 60)}s`;
  return `${Math.floor(seconds)}s`;
}

function formatTime(value?: string | null): string {
  if (!value) return "—";
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString();
}

function statusColor(status?: string): string {
  if (status === "UP") return "green";
  if (status === "DOWN") return "red";
  if (status === "UNREACHABLE") return "default";
  return "orange";
}

export default function PXFMonitorPanel() {
  const { data, loading, error, refresh } = useApi(() => getPXFOverview(), []);
  const hosts: HostPXFStatus[] = data?.hosts ?? [];
  const activity = data?.activity;
  const activities = activity?.activities ?? [];
  const upCount = hosts.filter((host) => host.status === "UP").length;
  const downCount = hosts.length - upCount;

  return (
    <div>
      <ErrorAlert error={error} />
      <Space align="center" wrap style={{ marginBottom: 16 }}>
        <Title level={4} style={{ margin: 0 }}>
          PXF service and activity
        </Title>
        <Button icon={<ReloadOutlined />} onClick={refresh} loading={loading}>
          Refresh
        </Button>
        {data && (
          <Text type="secondary">Probed {new Date(data.generatedAt).toLocaleString()}</Text>
        )}
      </Space>

      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 16 }}
        message="PXF monitoring is read-only"
        description="Service status comes from each host agent's probe of the local PXF actuator endpoints. Active requests come from pxf_stat_activity in a database that has the pxf extension enabled."
      />
      {data?.hostsError && (
        <Alert type="warning" showIcon style={{ marginBottom: 16 }} message="PXF service probes are unavailable" description={data.hostsError} />
      )}
      {hosts.length > 0 && upCount === 0 && (
        <Alert
          type="warning"
          showIcon
          style={{ marginBottom: 16 }}
          message="No PXF service is currently reachable"
          description="Install and start PXF on the cluster hosts, or verify the local actuator port (default 5888)."
        />
      )}

      <Spin spinning={loading}>
        {data && (
          <>
            <Row gutter={[16, 16]} style={{ marginBottom: 16 }}>
              <Col flex="1 1 170px">
                <Card>
                  <Statistic title="PXF services UP" value={`${upCount}/${hosts.length}`} />
                </Card>
              </Col>
              <Col flex="1 1 170px">
                <Card>
                  <Statistic title="Unreachable / DOWN" value={downCount} />
                </Card>
              </Col>
              <Col flex="1 1 170px">
                <Card>
                  <Statistic title="Active PXF requests" value={activities.length} />
                </Card>
              </Col>
              <Col flex="1 1 170px">
                <Card>
                  <Statistic
                    title="PXF extension"
                    value={activity?.extensionVersion || "—"}
                    suffix={
                      activity?.database ? (
                        <span style={{ marginLeft: 8 }}>@ {activity.database}</span>
                      ) : undefined
                    }
                  />
                </Card>
              </Col>
            </Row>

            <Card title="PXF service status per host" style={{ marginBottom: 16 }}>
              {hosts.length === 0 ? (
                <Empty description="No PXF service probes have been collected yet" />
              ) : (
                <Table
                  size="small"
                  pagination={false}
                  dataSource={hosts}
                  rowKey="hostname"
                  scroll={{ x: 1050 }}
                  columns={[
                    { title: "Host", dataIndex: "hostname", key: "hostname" },
                    {
                      title: "Status",
                      dataIndex: "status",
                      key: "status",
                      render: (value: string) => <Tag color={statusColor(value)}>{value || "UNKNOWN"}</Tag>,
                    },
                    { title: "Version", dataIndex: "version", key: "version" },
                    { title: "API", dataIndex: "apiVersion", key: "apiVersion" },
                    {
                      title: "Uptime",
                      dataIndex: "processUptimeSeconds",
                      key: "processUptimeSeconds",
                      render: (value: number) => formatDuration(value),
                    },
                    {
                      title: "CPU",
                      dataIndex: "processCpuUsage",
                      key: "processCpuUsage",
                      render: (value: number) => `${(value * 100).toFixed(2)}%`,
                    },
                    {
                      title: "JVM memory used",
                      dataIndex: "jvmMemoryUsedBytes",
                      key: "jvmMemoryUsedBytes",
                      render: (value: number) => formatBytes(value),
                    },
                    {
                      title: "Metrics",
                      dataIndex: "metricCount",
                      key: "metricCount",
                      render: (value: number) => value.toLocaleString(),
                    },
                    {
                      title: "Error",
                      dataIndex: "error",
                      key: "error",
                      width: 300,
                      ellipsis: true,
                      render: (value?: string) => value || "—",
                    },
                  ]}
                />
              )}
            </Card>

            <Card title="Active PXF requests">
              {!activity?.available ? (
                <Alert
                  type="warning"
                  showIcon
                  message="PXF activity view is unavailable"
                  description={
                    activity?.message ||
                    "No pxf_stat_activity view was found. Install the pxf extension in a database to enable activity monitoring."
                  }
                />
              ) : (
                <>
                  {activity.message && (
                    <Alert type="warning" showIcon style={{ marginBottom: 16 }} message="PXF activity could not be read" description={activity.message} />
                  )}
                  <Table
                    size="small"
                    dataSource={activities}
                    rowKey={(row: PXFActivity) =>
                      `${row.segmentId}-${row.sessionId}-${row.commandCount}-${row.xid}-${row.operation}`
                    }
                    pagination={activities.length > 20 ? { pageSize: 20, showSizeChanger: true } : false}
                    scroll={{ x: 1400 }}
                    locale={{ emptyText: <Empty description="No active PXF requests" /> }}
                    columns={[
                      { title: "Segment", dataIndex: "segmentId", key: "segmentId" },
                      {
                        title: "Session",
                        dataIndex: "sessionId",
                        key: "sessionId",
                        render: (value: number) => (
                          <Link to={`/session/${value}`} className="mono">
                            {value}
                          </Link>
                        ),
                      },
                      { title: "Command", dataIndex: "commandCount", key: "commandCount" },
                      { title: "Operation", dataIndex: "operation", key: "operation" },
                      { title: "User", dataIndex: "user", key: "user" },
                      { title: "Profile", dataIndex: "profile", key: "profile" },
                      { title: "Server", dataIndex: "server", key: "server" },
                      {
                        title: "Table",
                        key: "table",
                        render: (_: unknown, row: PXFActivity) =>
                          row.schemaName || row.tableName
                            ? `${row.schemaName}.${row.tableName}`
                            : "—",
                      },
                      { title: "Data source", dataIndex: "dataSource", key: "dataSource" },
                      { title: "PXF host", dataIndex: "pxfHost", key: "pxfHost" },
                      {
                        title: "Started",
                        dataIndex: "queryStart",
                        key: "queryStart",
                        render: (value: string | null) => formatTime(value),
                      },
                    ]}
                  />
                </>
              )}
            </Card>
          </>
        )}
        {!data && !loading && !error && (
          <Card>
            <Empty description="No PXF overview available" />
          </Card>
        )}
      </Spin>
    </div>
  );
}
