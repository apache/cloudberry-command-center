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

import { useMemo, useState } from "react";
import { Alert, Button, Card, Col, Descriptions, Empty, Row, Select, Space, Spin, Statistic, Table, Tag, Typography } from "antd";
import { ReloadOutlined } from "@ant-design/icons";
import { useApi } from "../hooks/useApi";
import { getBackupHistory, type BackupRecord } from "../api/client";
import ErrorAlert from "../components/ErrorAlert";

const { Title, Text } = Typography;

function formatTime(value?: string | null): string {
  if (!value) return "—";
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString();
}

function formatTimestamp(value: string): string {
  return value.length === 14
    ? `${value.slice(0, 4)}-${value.slice(4, 6)}-${value.slice(6, 8)} ${value.slice(8, 10)}:${value.slice(10, 12)}:${value.slice(12, 14)}`
    : value;
}

function formatDuration(seconds?: number): string {
  if (seconds === undefined || seconds === null) return "—";
  if (seconds < 60) return `${seconds.toFixed(1)}s`;
  const minutes = Math.floor(seconds / 60);
  const rest = Math.round(seconds % 60);
  return `${minutes}m ${rest}s`;
}

function statusColor(status: string): string {
  const normalized = status.toLowerCase();
  if (normalized === "success") return "green";
  if (normalized === "failure") return "red";
  if (normalized === "in progress") return "blue";
  return "default";
}

function typeColor(type: string): string {
  if (type === "incremental") return "purple";
  if (type === "data-only") return "cyan";
  if (type === "metadata-only") return "gold";
  return "blue";
}

function BackupDetail({ record }: { record: BackupRecord }) {
  return (
    <Descriptions size="small" bordered column={{ xs: 1, sm: 2, md: 3 }}>
      <Descriptions.Item label="Backup ID">
        <span className="mono">{record.timestamp}</span>
      </Descriptions.Item>
      <Descriptions.Item label="End time">{formatTime(record.endTime)}</Descriptions.Item>
      <Descriptions.Item label="Database version">{record.databaseVersion || "—"}</Descriptions.Item>
      <Descriptions.Item label="Backup directory" span={2}>
        <span className="mono">{record.backupDir || "—"}</span>
      </Descriptions.Item>
      <Descriptions.Item label="Segments">{record.segmentCount}</Descriptions.Item>
      <Descriptions.Item label="With statistics">{record.withStatistics ? "Yes" : "No"}</Descriptions.Item>
      <Descriptions.Item label="Plugin version">{record.pluginVersion || "—"}</Descriptions.Item>
    </Descriptions>
  );
}

export default function BackupsPage() {
  const { data, loading, error, refresh } = useApi(() => getBackupHistory(), []);
  const [statusFilter, setStatusFilter] = useState<string | undefined>();
  const [databaseFilter, setDatabaseFilter] = useState<string | undefined>();

  const backups = data?.backups ?? [];
  const databases = useMemo(
    () => Array.from(new Set(backups.map((backup) => backup.database).filter(Boolean))).sort(),
    [backups],
  );
  const statuses = useMemo(
    () => Array.from(new Set(backups.map((backup) => backup.status).filter(Boolean))).sort(),
    [backups],
  );
  const filteredBackups = backups.filter(
    (backup) =>
      (!statusFilter || backup.status === statusFilter) &&
      (!databaseFilter || backup.database === databaseFilter),
  );

  return (
    <div>
      <Space align="center" wrap style={{ marginBottom: 16 }}>
        <Title level={3} style={{ margin: 0 }}>
          Backups
        </Title>
        <Button icon={<ReloadOutlined />} onClick={refresh} loading={loading}>
          Refresh
        </Button>
        {data && <Text type="secondary">Read at {new Date(data.generatedAt).toLocaleString()}</Text>}
      </Space>

      <ErrorAlert error={error} />
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 16 }}
        message="Read-only cloudberry-backup history"
        description="The Backups page reads gpbackup_history.db from the coordinator data directory. It shows completed, failed and in-progress gpbackup records and never changes backup history."
      />

      <Spin spinning={loading}>
        {data && !data.available && (
          <Card>
            <Empty description={data.message || "No backup history is available"} />
            {data.historyFile && (
              <Text type="secondary" style={{ display: "block", textAlign: "center" }}>
                Expected history database: <span className="mono">{data.historyFile}</span>
              </Text>
            )}
          </Card>
        )}

        {data?.available && (
          <>
            <Row gutter={[16, 16]} style={{ marginBottom: 16 }}>
              <Col flex="1 1 160px">
                <Card>
                  <Statistic title="Backups" value={data.summary.total} />
                </Card>
              </Col>
              <Col flex="1 1 160px">
                <Card>
                  <Statistic title="Successful" value={data.summary.successful} />
                </Card>
              </Col>
              <Col flex="1 1 160px">
                <Card>
                  <Statistic title="Failed" value={data.summary.failed} />
                </Card>
              </Col>
              <Col flex="1 1 160px">
                <Card>
                  <Statistic title="In progress" value={data.summary.inProgress} />
                </Card>
              </Col>
              <Col flex="1 1 200px">
                <Card>
                  <Statistic
                    title="Last successful backup"
                    value={data.summary.lastSuccessAt ? formatTime(data.summary.lastSuccessAt) : "—"}
                  />
                </Card>
              </Col>
            </Row>

            <Card style={{ marginBottom: 16 }}>
              <Space wrap>
                <Select
                  allowClear
                  placeholder="Any database"
                  value={databaseFilter}
                  onChange={setDatabaseFilter}
                  options={databases.map((database) => ({ label: database, value: database }))}
                  style={{ width: 190 }}
                />
                <Select
                  allowClear
                  placeholder="Any status"
                  value={statusFilter}
                  onChange={setStatusFilter}
                  options={statuses.map((status) => ({ label: status, value: status }))}
                  style={{ width: 170 }}
                />
                <Text type="secondary">
                  Showing {filteredBackups.length} of {backups.length} backup records
                </Text>
              </Space>
            </Card>

            <Card title="Backup history">
              <Table
                size="small"
                dataSource={filteredBackups}
                rowKey="timestamp"
                scroll={{ x: 1500 }}
                pagination={{ pageSize: 20, showSizeChanger: true }}
                expandable={{
                  expandedRowRender: (record: BackupRecord) => <BackupDetail record={record} />,
                }}
                columns={[
                  {
                    title: "Backup time",
                    dataIndex: "backupTime",
                    key: "backupTime",
                    width: 190,
                    render: (_: string | null, row: BackupRecord) => (
                      <span className="mono" title={formatTimestamp(row.timestamp)}>
                        {formatTime(row.backupTime) || formatTimestamp(row.timestamp)}
                      </span>
                    ),
                  },
                  {
                    title: "Status",
                    dataIndex: "status",
                    key: "status",
                    width: 120,
                    render: (value: string) => <Tag color={statusColor(value)}>{value || "Unknown"}</Tag>,
                  },
                  { title: "Database", dataIndex: "database", key: "database", width: 130 },
                  {
                    title: "Type",
                    dataIndex: "backupType",
                    key: "backupType",
                    width: 130,
                    render: (value: string) => <Tag color={typeColor(value)}>{value}</Tag>,
                  },
                  {
                    title: "Duration",
                    dataIndex: "durationSeconds",
                    key: "durationSeconds",
                    width: 110,
                    render: (value: number) => formatDuration(value),
                  },
                  {
                    title: "Compression",
                    dataIndex: "compressionType",
                    key: "compressionType",
                    width: 120,
                    render: (value: string, row: BackupRecord) => (row.compressed ? value || "compressed" : "none"),
                  },
                  {
                    title: "Plugin",
                    dataIndex: "plugin",
                    key: "plugin",
                    width: 140,
                    render: (value: string) => value || "local",
                  },
                  { title: "Backup version", dataIndex: "backupVersion", key: "backupVersion", width: 130 },
                  {
                    title: "Deleted",
                    key: "deleted",
                    width: 150,
                    render: (_: unknown, row: BackupRecord) =>
                      row.deleted ? <Tag color="red">{formatTimestamp(row.dateDeleted)}</Tag> : "—",
                  },
                ]}
              />
            </Card>

            {data.historyFile && (
              <Text type="secondary" style={{ display: "block", marginTop: 12 }}>
                Source: <span className="mono">{data.historyFile}</span>
              </Text>
            )}
          </>
        )}
      </Spin>
    </div>
  );
}
