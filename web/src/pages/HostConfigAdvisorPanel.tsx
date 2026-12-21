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

import { useState } from "react";
import { Alert, Button, Card, Col, Empty, Row, Select, Space, Spin, Statistic, Table, Tag, Typography } from "antd";
import { ReloadOutlined } from "@ant-design/icons";
import { useApi } from "../hooks/useApi";
import { getHostConfigAdvisor, type ConfigAdvisorCheck } from "../api/client";
import ErrorAlert from "../components/ErrorAlert";
import { useTheme } from "../contexts/ThemeContext";
import { getCodeBlockStyle } from "../theme";

const { Title, Text } = Typography;

function severityColor(severity: string): string {
  if (severity === "critical") return "red";
  if (severity === "warning") return "orange";
  if (severity === "info") return "blue";
  if (severity === "ok") return "green";
  return "default";
}

function severityLabel(severity: string): string {
  return severity === "ok" ? "OK" : severity.toUpperCase();
}

function HostCheckCard({ check }: { check: ConfigAdvisorCheck }) {
  const { mode } = useTheme();
  const codeStyle = getCodeBlockStyle(mode);
  return (
    <Card size="small" style={{ marginBottom: 12 }}>
      <Space wrap align="center" size={[8, 8]}>
        <Tag color={severityColor(check.severity)}>{severityLabel(check.severity)}</Tag>
        <span className="mono">{check.setting}</span>
        <Text strong>{check.title}</Text>
      </Space>

      <div style={{ marginTop: 12 }}>
        <Space wrap size={[8, 8]}>
          <Tag color="blue">Current: {check.current}</Tag>
          <Tag color="geekblue">Recommended: {check.recommended}</Tag>
        </Space>
      </div>
      <div style={{ marginTop: 10 }}>{check.reason}</div>
      {check.details && check.details.length > 0 && (
        <Space wrap size={[8, 8]} style={{ marginTop: 10 }}>
          {check.details.map((detail) => (
            <Tag key={`${check.id}-${detail.label}`} style={{ whiteSpace: "normal" }}>
              {detail.label}: {detail.value}
            </Tag>
          ))}
        </Space>
      )}
      {check.fix && <pre style={{ ...codeStyle, marginTop: 12, marginBottom: 0 }}>{check.fix}</pre>}
      {check.docUrl && (
        <div style={{ marginTop: 10 }}>
          <a href={check.docUrl} target="_blank" rel="noreferrer">
            Documentation
          </a>
        </div>
      )}
    </Card>
  );
}

export default function HostConfigAdvisorPanel() {
  const { data, loading, refreshing, error, refresh } = useApi((signal) => getHostConfigAdvisor({ signal }), []);
  const [severityFilter, setSeverityFilter] = useState("all");
  const checks = data?.checks ?? [];
  const filtered = severityFilter === "all" ? checks : checks.filter((check) => check.severity === severityFilter);
  const severityOptions = data
    ? [
        { label: `All (${data.summary.total})`, value: "all" },
        { label: `Critical (${data.summary.critical})`, value: "critical" },
        { label: `Warning (${data.summary.warning})`, value: "warning" },
        { label: `Info (${data.summary.info})`, value: "info" },
        { label: `OK (${data.summary.ok})`, value: "ok" },
        { label: `Unknown (${data.summary.unknown})`, value: "unknown" },
      ]
    : [];

  const matrixColumns = [
    { title: "Host", dataIndex: "host", key: "host", fixed: "left" as const, width: 120 },
    {
      title: "Role",
      dataIndex: "role",
      key: "role",
      width: 120,
      render: (value: string) => <Tag color={value === "coordinator" ? "gold" : "blue"}>{value}</Tag>,
    },
    {
      title: "Segment IDs",
      dataIndex: "segmentIds",
      key: "segmentIds",
      width: 120,
      render: (value?: number[]) => (value && value.length ? value.join(", ") : "—"),
    },
    ...(data?.matrixColumns ?? []).map((column) => ({
      title: column.unit ? `${column.label} (${column.unit})` : column.label,
      key: column.name,
      width: 170,
      render: (_: unknown, row: { values: Record<string, string> }) => (
        <span className="mono">{row.values[column.name] ?? "—"}</span>
      ),
    })),
  ];

  return (
    <div>
      <Space align="center" wrap style={{ marginBottom: 16 }}>
        <Title level={4} style={{ margin: 0 }}>
          Host OS checks
        </Title>
        <Button icon={<ReloadOutlined />} onClick={refresh} loading={loading || refreshing}>
          Refresh
        </Button>
        {data && (
          <Text type="secondary">
            Generated {new Date(data.generatedAt).toLocaleString()} · {data.hostCount} hosts
          </Text>
        )}
      </Space>

      <ErrorAlert error={error} />
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 16 }}
        message="Read-only host OS checks"
        description="OS snapshots are collected by the host agents. Suggested sysctl snippets, limits changes and disk commands are never applied automatically."
      />
      {data && data.hostCount === 0 && (
        <Alert
          type="warning"
          showIcon
          style={{ marginBottom: 16 }}
          message="Host OS snapshots are not available yet"
          description="The host agents have not reported an OS snapshot since the last Command Center restart. Check again after the next host stat collection."
        />
      )}

      <Spin spinning={loading}>
        {data && data.hostCount > 0 && (
          <>
            <Row gutter={[16, 16]} style={{ marginBottom: 16 }}>
              <Col flex="1 1 160px">
                <Card>
                  <Statistic title="Critical" value={data.summary.critical} />
                </Card>
              </Col>
              <Col flex="1 1 160px">
                <Card>
                  <Statistic title="Warning" value={data.summary.warning} />
                </Card>
              </Col>
              <Col flex="1 1 160px">
                <Card>
                  <Statistic title="Info" value={data.summary.info} />
                </Card>
              </Col>
              <Col flex="1 1 160px">
                <Card>
                  <Statistic title="OK" value={data.summary.ok} />
                </Card>
              </Col>
              <Col flex="1 1 160px">
                <Card>
                  <Statistic title="Unknown" value={data.summary.unknown} />
                </Card>
              </Col>
            </Row>

            <Card title="Hosts × OS settings matrix" style={{ marginBottom: 16 }}>
              <Table
                size="small"
                pagination={false}
                dataSource={data.matrixRows}
                rowKey="host"
                columns={matrixColumns}
                scroll={{ x: 1800 }}
              />
            </Card>

            <Card
              title={`Host OS checks (${filtered.length} of ${data.summary.total})`}
              extra={
                <Select
                  value={severityFilter}
                  onChange={setSeverityFilter}
                  options={severityOptions}
                  style={{ width: 190 }}
                />
              }
            >
              {filtered.length === 0 ? (
                <Empty description="No host checks match this severity" />
              ) : (
                filtered.map((check) => <HostCheckCard key={check.id} check={check} />)
              )}
            </Card>
          </>
        )}
        {!data && !loading && !error && (
          <Card>
            <Empty description="No host OS Config Advisor report available" />
          </Card>
        )}
      </Spin>
    </div>
  );
}
