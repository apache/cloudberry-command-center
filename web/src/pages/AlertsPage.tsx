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
import { Alert, Button, Card, Modal, Space, Table, Tabs, Tag, Tooltip, Typography, message } from "antd";
import { ReloadOutlined } from "@ant-design/icons";
import { ackAlert, getAlerts, type AlertItem, type AlertRuleView } from "../api/client";
import { useApi } from "../hooks/useApi";
import { useLiveRefresh } from "../hooks/useLiveRefresh";
import { useAuth } from "../contexts/AuthContext";
import ErrorAlert from "../components/ErrorAlert";

const { Title, Text } = Typography;

function severityColor(severity: string): string {
  return severity === "critical" ? "red" : "orange";
}

function formatTime(value?: string): string {
  if (!value) return "—";
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString();
}

function formatDuration(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds <= 0) return "immediate";
  if (seconds < 60) return `${Math.round(seconds)}s`;
  if (seconds < 3600) return `${Math.round(seconds / 60)}m`;
  return `${(seconds / 3600).toFixed(1)}h`;
}

function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB"];
  let value = bytes;
  let index = 0;
  while (value >= 1024 && index < units.length - 1) {
    value /= 1024;
    index++;
  }
  return `${value.toFixed(value >= 10 ? 0 : 1)} ${units[index]}`;
}

function formatThreshold(rule: AlertRuleView): string {
  if (!rule.thresholdUnit) return "—";
  if (rule.thresholdUnit === "seconds") return formatDuration(rule.threshold);
  if (rule.thresholdUnit === "bytes") return formatBytes(rule.threshold);
  if (rule.thresholdUnit === "percent") return `${rule.threshold}%`;
  return `${rule.threshold} ${rule.thresholdUnit}`;
}

function Stat({ label, value, color }: { label: string; value: number; color?: string }) {
  return (
    <Card size="small" styles={{ body: { padding: "12px 16px" } }}>
      <Text type="secondary" style={{ fontSize: 12 }}>{label}</Text>
      <div style={{ fontSize: 26, fontWeight: 700, color }}>{value}</div>
    </Card>
  );
}

export default function AlertsPage() {
  const { user } = useAuth();
  const canOperate = user?.role === "operator" || user?.role === "admin";
  const { data, loading, error, refresh } = useApi(() => getAlerts(), []);
  useLiveRefresh(refresh);
  const [acking, setAcking] = useState<string | null>(null);

  const acknowledge = (alert: AlertItem) => {
    Modal.confirm({
      title: "Acknowledge alert",
      content: alert.title,
      okText: "Acknowledge",
      onOk: async () => {
        setAcking(alert.id);
        try {
          await ackAlert(alert.id);
          message.success("Alert acknowledged");
          refresh();
        } catch (err) {
          message.error(`Failed to acknowledge: ${err instanceof Error ? err.message : String(err)}`);
        } finally {
          setAcking(null);
        }
      },
    });
  };

  const activeColumns = [
    {
      title: "Severity",
      dataIndex: "severity",
      key: "severity",
      width: 100,
      render: (value: string) => <Tag color={severityColor(value)}>{value}</Tag>,
    },
    {
      title: "Alert",
      dataIndex: "title",
      key: "title",
      render: (value: string, record: AlertItem) => (
        <div>
          <Text strong>{value}</Text>
          {record.detail && <div><Text type="secondary" style={{ fontSize: 12 }}>{record.detail}</Text></div>}
        </div>
      ),
    },
    { title: "Rule", dataIndex: "ruleId", key: "ruleId", width: 170 },
    { title: "Target", dataIndex: "target", key: "target", width: 230 },
    {
      title: "Fired at",
      dataIndex: "firedAt",
      key: "firedAt",
      width: 180,
      render: (value: string) => <span className="mono" style={{ fontSize: 12 }}>{formatTime(value)}</span>,
    },
    {
      title: "Acknowledged",
      key: "acknowledged",
      width: 220,
      render: (_: unknown, record: AlertItem) => record.acknowledgedAt ? (
        <Text type="secondary" style={{ fontSize: 12 }}>
          {record.acknowledgedBy} · {formatTime(record.acknowledgedAt)}
        </Text>
      ) : (
        <Tooltip title={canOperate ? undefined : "Operator or admin role required"}>
          <Button
            size="small"
            disabled={!canOperate}
            loading={acking === record.id}
            onClick={() => acknowledge(record)}
          >
            Acknowledge
          </Button>
        </Tooltip>
      ),
    },
  ];

  const historyColumns = [
    {
      title: "Severity",
      dataIndex: "severity",
      key: "severity",
      width: 100,
      render: (value: string) => <Tag color={severityColor(value)}>{value}</Tag>,
    },
    {
      title: "Alert",
      dataIndex: "title",
      key: "title",
      render: (value: string, record: AlertItem) => (
        <div>
          <Text strong>{value}</Text>
          <div><Text type="secondary" style={{ fontSize: 12 }}>{record.ruleId} · {record.target}</Text></div>
        </div>
      ),
    },
    {
      title: "Fired at",
      dataIndex: "firedAt",
      key: "firedAt",
      width: 180,
      render: (value: string) => <span className="mono" style={{ fontSize: 12 }}>{formatTime(value)}</span>,
    },
    {
      title: "Resolved at",
      dataIndex: "resolvedAt",
      key: "resolvedAt",
      width: 180,
      render: (value?: string) => <span className="mono" style={{ fontSize: 12 }}>{formatTime(value)}</span>,
    },
    {
      title: "Acknowledged by",
      key: "acknowledged",
      width: 220,
      render: (_: unknown, record: AlertItem) => record.acknowledgedBy || "—",
    },
  ];

  const rulesColumns = [
    { title: "Rule", dataIndex: "name", key: "name", width: 220 },
    { title: "Description", dataIndex: "description", key: "description" },
    {
      title: "Enabled",
      dataIndex: "enabled",
      key: "enabled",
      width: 90,
      render: (value: boolean) => <Tag color={value ? "green" : "default"}>{value ? "Yes" : "No"}</Tag>,
    },
    {
      title: "Severity",
      dataIndex: "severity",
      key: "severity",
      width: 100,
      render: (value: string) => <Tag color={severityColor(value)}>{value}</Tag>,
    },
    {
      title: "Threshold",
      dataIndex: "threshold",
      key: "threshold",
      width: 120,
      render: (_: unknown, record: AlertRuleView) => <span className="mono">{formatThreshold(record)}</span>,
    },
    {
      title: "For",
      dataIndex: "forSeconds",
      key: "forSeconds",
      width: 100,
      render: (value: number) => <span className="mono">{formatDuration(value)}</span>,
    },
  ];

  const active = data?.active ?? [];
  const history = data?.history ?? [];
  const rules = data?.rules ?? [];

  return (
    <div>
      <Space align="center" wrap style={{ marginBottom: 16 }}>
        <Title level={3} style={{ margin: 0 }}>Alerts</Title>
        <Button icon={<ReloadOutlined />} loading={loading} onClick={refresh}>Refresh</Button>
        {data && <Text type="secondary">evaluated every {formatDuration(data.evaluationIntervalSeconds)}</Text>}
      </Space>
      <ErrorAlert error={error} />

      {data && !data.enabled && (
        <Alert
          type="warning"
          showIcon
          style={{ marginBottom: 16 }}
          message="Alert evaluation is disabled"
          description="Set alerts.enabled: true in the configuration and restart to evaluate the built-in rules."
        />
      )}

      <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(150px, 1fr))", gap: 12, marginBottom: 16 }}>
        <Stat label="Active alerts" value={data?.summary.active ?? 0} />
        <Stat label="Critical" value={data?.summary.critical ?? 0} color="#cf6b6b" />
        <Stat label="Warning" value={data?.summary.warning ?? 0} color="#d4915a" />
        <Stat label="Acknowledged" value={data?.summary.acknowledged ?? 0} />
        <Stat label="History" value={history.length} />
      </div>

      <Card>
        <Tabs
          defaultActiveKey="active"
          items={[
            {
              key: "active",
              label: `Active (${active.length})`,
              children: (
                <Table
                  size="small"
                  dataSource={active}
                  rowKey="id"
                  loading={loading}
                  pagination={{ pageSize: 20, hideOnSinglePage: true }}
                  scroll={{ x: 1200 }}
                  locale={{ emptyText: "No active alerts" }}
                  columns={activeColumns}
                />
              ),
            },
            {
              key: "history",
              label: `History (${history.length})`,
              children: (
                <Table
                  size="small"
                  dataSource={history}
                  rowKey="id"
                  loading={loading}
                  pagination={{ pageSize: 20, hideOnSinglePage: true }}
                  scroll={{ x: 1000 }}
                  locale={{ emptyText: "No resolved alerts yet" }}
                  columns={historyColumns}
                />
              ),
            },
            {
              key: "rules",
              label: `Rules (${rules.length})`,
              children: (
                <>
                  <Alert
                    type="info"
                    showIcon
                    style={{ marginBottom: 12 }}
                    message="Built-in rules are configured in the alerts section"
                    description="Enable, disable, or tune thresholds and duration (for) in cloudberry-command-center.yaml, then restart. Alerts are evaluated in the background from segment health, active queries, and host metrics."
                  />
                  <Table
                    size="small"
                    dataSource={rules}
                    rowKey="id"
                    loading={loading}
                    pagination={false}
                    scroll={{ x: 1100 }}
                    columns={rulesColumns}
                  />
                </>
              ),
            },
          ]}
        />
      </Card>
    </div>
  );
}
