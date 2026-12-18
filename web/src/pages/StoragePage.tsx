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

import { Alert, Button, Card, Col, Empty, Progress, Row, Space, Statistic, Table, Tabs, Typography } from "antd";
import { ReloadOutlined } from "@ant-design/icons";
import { Link, useNavigate } from "react-router-dom";
import { useApi } from "../hooks/useApi";
import { getStorage, type StorageSkew, type StorageTable, type StorageWorkfileQuery } from "../api/client";
import ErrorAlert from "../components/ErrorAlert";
import { tableBrowserPath } from "../tableLinks";

const { Title, Text } = Typography;

function formatBytes(value?: number | null): string {
  if (!value) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB", "PB"];
  const index = Math.min(Math.floor(Math.log(value) / Math.log(1024)), units.length - 1);
  return `${(value / Math.pow(1024, index)).toFixed(2)} ${units[index]}`;
}

function formatCollectedAt(value?: string): string {
  if (!value) return "";
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString();
}

function tableTotal(table: StorageTable): number {
  return table.tableBytes + table.indexBytes;
}

export default function StoragePage() {
  const navigate = useNavigate();
  const { data, loading, error, refresh } = useApi(() => getStorage(), []);

  const databases = data?.databases ?? [];
  const schemas = data?.schemas ?? [];
  const tables = data?.tables ?? [];
  const skew = data?.skew ?? [];
  const workfileSegments = data?.workfileSegments ?? [];
  const workfileQueries = data?.workfileQueries ?? [];
  const hostDisks = data?.hostDisks ?? [];

  const totalDatabaseBytes = databases.reduce((sum, database) => sum + database.sizeBytes, 0);
  const largestTable = tables[0];
  const worstSkew = skew[0];
  const totalWorkfileBytes = workfileSegments.reduce((sum, row) => sum + row.sizeBytes, 0);

  const flatHostDisks = hostDisks.flatMap((host) =>
    host.filesystems.map((filesystem) => ({
      hostname: host.hostname,
      ...filesystem,
    })),
  );

  const databaseColumns = [
    { title: "Database", dataIndex: "name", key: "name" },
    {
      title: "Size",
      dataIndex: "sizeBytes",
      key: "sizeBytes",
      align: "right" as const,
      render: (value: number) => formatBytes(value),
    },
  ];

  const schemaColumns = [
    { title: "Database", dataIndex: "database", key: "database" },
    { title: "Schema", dataIndex: "schema", key: "schema" },
    {
      title: "Tables",
      dataIndex: "tableBytes",
      key: "tableBytes",
      align: "right" as const,
      render: (value: number) => formatBytes(value),
    },
    {
      title: "Indexes",
      dataIndex: "indexBytes",
      key: "indexBytes",
      align: "right" as const,
      render: (value: number) => formatBytes(value),
    },
    {
      title: "Total",
      key: "total",
      align: "right" as const,
      render: (_: unknown, row: (typeof schemas)[number]) =>
        formatBytes(row.tableBytes + row.indexBytes),
    },
  ];

  const tableColumns = [
    { title: "Database", dataIndex: "database", key: "database" },
    { title: "Schema", dataIndex: "schema", key: "schema" },
    {
      title: "Table",
      dataIndex: "table",
      key: "table",
      render: (value: string, row: StorageTable) => (
        <Link to={tableBrowserPath(row.database, row.schema, row.table)}>
          <span className="mono">{value}</span>
        </Link>
      ),
    },
    {
      title: "Data",
      dataIndex: "dataBytes",
      key: "dataBytes",
      align: "right" as const,
      render: (value: number) => formatBytes(value),
    },
    {
      title: "TOAST",
      dataIndex: "toastBytes",
      key: "toastBytes",
      align: "right" as const,
      render: (value: number) => formatBytes(value),
    },
    {
      title: "Additional",
      dataIndex: "additionalBytes",
      key: "additionalBytes",
      align: "right" as const,
      render: (value: number) => formatBytes(value),
    },
    {
      title: "Indexes",
      dataIndex: "indexBytes",
      key: "indexBytes",
      align: "right" as const,
      render: (value: number) => formatBytes(value),
    },
    {
      title: "Total",
      key: "total",
      align: "right" as const,
      render: (_: unknown, row: StorageTable) => formatBytes(tableTotal(row)),
    },
  ];

  const skewColumns = [
    { title: "Database", dataIndex: "database", key: "database" },
    { title: "Schema", dataIndex: "schema", key: "schema" },
    {
      title: "Table",
      dataIndex: "table",
      key: "table",
      render: (value: string, row: StorageSkew) => (
        <Link to={tableBrowserPath(row.database, row.schema, row.table)}>
          <span className="mono">{value}</span>
        </Link>
      ),
    },
    {
      title: "Skew coefficient",
      dataIndex: "coefficient",
      key: "coefficient",
      align: "right" as const,
      render: (value: number) => value.toFixed(2),
    },
    {
      title: "Segments",
      key: "segments",
      render: (_: unknown, row: StorageSkew) => `${row.segments.length} segments`,
    },
  ];

  const workfileSegmentColumns = [
    { title: "Segment", dataIndex: "segmentId", key: "segmentId" },
    { title: "Host", dataIndex: "hostname", key: "hostname" },
    {
      title: "Spill size",
      dataIndex: "sizeBytes",
      key: "sizeBytes",
      align: "right" as const,
      render: (value: number) => formatBytes(value),
    },
    { title: "Files", dataIndex: "numFiles", key: "numFiles", align: "right" as const },
  ];

  const workfileQueryColumns = [
    {
      title: "Query",
      key: "query",
      width: 120,
      render: (_: unknown, row: StorageWorkfileQuery) =>
        row.ssid > 0 ? (
          <Button
            type="link"
            className="mono"
            onClick={() => navigate(`/query/${row.ssid}/${row.ccnt}`)}
          >
            {row.ssid}/{row.ccnt}
          </Button>
        ) : (
          "—"
        ),
    },
    { title: "User", dataIndex: "user", key: "user" },
    { title: "Database", dataIndex: "database", key: "database" },
    { title: "Segment", dataIndex: "segmentId", key: "segmentId" },
    {
      title: "Spill size",
      dataIndex: "sizeBytes",
      key: "sizeBytes",
      align: "right" as const,
      render: (value: number) => formatBytes(value),
    },
    { title: "Files", dataIndex: "numFiles", key: "numFiles", align: "right" as const },
    {
      title: "Query text",
      dataIndex: "queryText",
      key: "queryText",
      width: 420,
      ellipsis: true,
      render: (value: string) => (
        <span className="mono truncate" title={value}>
          {value}
        </span>
      ),
    },
  ];

  const hostDiskColumns = [
    { title: "Host", dataIndex: "hostname", key: "hostname" },
    {
      title: "Mount point / data directory",
      dataIndex: "mountPoint",
      key: "mountPoint",
      render: (value: string) => <code>{value}</code>,
    },
    { title: "Device", dataIndex: "device", key: "device", ellipsis: true },
    { title: "FS type", dataIndex: "fsType", key: "fsType" },
    {
      title: "Total",
      dataIndex: "totalBytes",
      key: "totalBytes",
      align: "right" as const,
      render: (value: number) => formatBytes(value),
    },
    {
      title: "Used",
      dataIndex: "usedBytes",
      key: "usedBytes",
      align: "right" as const,
      render: (value: number) => formatBytes(value),
    },
    {
      title: "Available",
      dataIndex: "availableBytes",
      key: "availableBytes",
      align: "right" as const,
      render: (value: number) => formatBytes(value),
    },
    {
      title: "Usage",
      dataIndex: "usedPercent",
      key: "usedPercent",
      width: 180,
      render: (value: number) => (
        <Progress
          percent={Math.round(value)}
          size="small"
          status={value >= 90 ? "exception" : value >= 75 ? "active" : "normal"}
        />
      ),
    },
  ];

  return (
    <div>
      <Space align="center" style={{ marginBottom: 16 }}>
        <Title level={3} style={{ margin: 0 }}>
          Storage
        </Title>
        <Button icon={<ReloadOutlined />} onClick={refresh} loading={loading}>
          Refresh
        </Button>
        {data?.collectedAt && (
          <Text type="secondary">Collected {formatCollectedAt(data.collectedAt)}</Text>
        )}
      </Space>

      <ErrorAlert error={error} />
      {data?.hostDisksError && (
        <Alert
          type="warning"
          showIcon
          style={{ marginBottom: 16 }}
          message="Host filesystem data is partially unavailable"
          description={data.hostDisksError}
        />
      )}

      <Row gutter={[16, 16]} style={{ marginBottom: 16 }}>
        <Col xs={12} md={6}>
          <Card loading={loading}>
            <Statistic title="Total Database Size" value={formatBytes(totalDatabaseBytes)} />
          </Card>
        </Col>
        <Col xs={12} md={6}>
          <Card loading={loading}>
            <Statistic
              title="Largest Table"
              value={largestTable ? formatBytes(tableTotal(largestTable)) : "—"}
              suffix={
                largestTable ? (
                  <span style={{ marginLeft: 8 }}>{largestTable.table}</span>
                ) : undefined
              }
            />
          </Card>
        </Col>
        <Col xs={12} md={6}>
          <Card loading={loading}>
            <Statistic
              title="Worst Skew"
              value={worstSkew ? worstSkew.coefficient.toFixed(2) : "—"}
              suffix={
                worstSkew ? (
                  <span style={{ marginLeft: 8 }}>{worstSkew.table}</span>
                ) : undefined
              }
            />
          </Card>
        </Col>
        <Col xs={12} md={6}>
          <Card loading={loading}>
            <Statistic title="Workfile Spill" value={formatBytes(totalWorkfileBytes)} />
          </Card>
        </Col>
      </Row>

      <Tabs
        defaultActiveKey="databases"
        items={[
          {
            key: "databases",
            label: "Databases & Schemas",
            children: (
              <>
                <Card title="Database sizes" style={{ marginBottom: 16 }}>
                  <Table
                    size="small"
                    loading={loading}
                    dataSource={databases}
                    columns={databaseColumns}
                    rowKey="name"
                    pagination={false}
                  />
                </Card>
                <Card title="Schema sizes (tables + indexes)">
                  <Table
                    size="small"
                    loading={loading}
                    dataSource={schemas}
                    columns={schemaColumns}
                    rowKey={(row) => `${row.database}-${row.schema}`}
                    pagination={false}
                    scroll={{ x: 700 }}
                  />
                </Card>
              </>
            ),
          },
          {
            key: "tables",
            label: "Largest Tables",
            children: (
              <Card title="Largest tables (top 50 across databases)">
                <Table
                  size="small"
                  loading={loading}
                  dataSource={tables}
                  columns={tableColumns}
                  rowKey={(row) => `${row.database}-${row.oid}`}
                  pagination={{ pageSize: 20, showSizeChanger: true }}
                  scroll={{ x: 1100 }}
                />
              </Card>
            ),
          },
          {
            key: "skew",
            label: "Data Skew",
            children: (
              <Card title="Data skew (worst offenders first)">
                <Alert
                  type="info"
                  showIcon
                  style={{ marginBottom: 16 }}
                  message="Skew coefficient from gp_toolkit.gp_skew_coefficients. Expand a row to see rows and size per segment."
                />
                <Table
                  size="small"
                  loading={loading}
                  dataSource={skew}
                  columns={skewColumns}
                  rowKey={(row) => `${row.database}-${row.oid}`}
                  pagination={false}
                  scroll={{ x: 800 }}
                  expandable={{
                    expandedRowRender: (row: StorageSkew) => (
                      <Table
                        size="small"
                        pagination={false}
                        dataSource={row.segments}
                        rowKey="segmentId"
                        columns={[
                          { title: "Segment", dataIndex: "segmentId", key: "segmentId" },
                          {
                            title: "Rows",
                            dataIndex: "rowCount",
                            key: "rowCount",
                            align: "right" as const,
                            render: (value: number) => value.toLocaleString(),
                          },
                          {
                            title: "Size",
                            dataIndex: "sizeBytes",
                            key: "sizeBytes",
                            align: "right" as const,
                            render: (value: number) => formatBytes(value),
                          },
                        ]}
                      />
                    ),
                  }}
                />
              </Card>
            ),
          },
          {
            key: "workfiles",
            label: "Workfile Spill",
            children: (
              <>
                <Card title="Current workfiles per segment" style={{ marginBottom: 16 }}>
                  <Table
                    size="small"
                    loading={loading}
                    dataSource={workfileSegments}
                    columns={workfileSegmentColumns}
                    rowKey={(row) => `${row.segmentId}-${row.hostname}`}
                    pagination={false}
                    locale={{ emptyText: <Empty description="No current workfiles" /> }}
                  />
                </Card>
                <Card title="Current workfiles per query">
                  <Table
                    size="small"
                    loading={loading}
                    dataSource={workfileQueries}
                    columns={workfileQueryColumns}
                    rowKey={(row) => `${row.ssid}-${row.ccnt}-${row.segmentId}-${row.pid}`}
                    pagination={{ pageSize: 20, showSizeChanger: true }}
                    scroll={{ x: 1100 }}
                    locale={{ emptyText: <Empty description="No current workfile queries" /> }}
                  />
                </Card>
              </>
            ),
          },
          {
            key: "hosts",
            label: "Host Disks",
            children: (
              <Card title="Disk usage per host and mount point">
                {flatHostDisks.length === 0 ? (
                  <Empty description="No host filesystem data reported yet" />
                ) : (
                  <Table
                    size="small"
                    loading={loading}
                    dataSource={flatHostDisks}
                    columns={hostDiskColumns}
                    rowKey={(row) => `${row.hostname}-${row.mountPoint}`}
                    pagination={false}
                    scroll={{ x: 1200 }}
                  />
                )}
              </Card>
            ),
          },
        ]}
      />
    </div>
  );
}
