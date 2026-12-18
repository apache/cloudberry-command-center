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
import { Link } from "react-router-dom";
import {
  Alert,
  Button,
  Card,
  Col,
  Descriptions,
  Empty,
  Row,
  Space,
  Spin,
  Statistic,
  Tabs,
  Tag,
  Typography,
} from "antd";
import { ReloadOutlined } from "@ant-design/icons";
import { useApi } from "../hooks/useApi";
import {
  getRecommendations,
  type RecommendationItem,
  type RecommendationThresholds,
} from "../api/client";
import ErrorAlert from "../components/ErrorAlert";
import { useTheme } from "../contexts/ThemeContext";
import { getCodeBlockStyle } from "../theme";
import { tableBrowserPath } from "../tableLinks";

const { Title, Text } = Typography;

function formatBytes(value?: number | null): string {
  if (!value) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB"];
  const index = Math.min(Math.floor(Math.log(value) / Math.log(1024)), units.length - 1);
  return `${(value / Math.pow(1024, index)).toFixed(2)} ${units[index]}`;
}

function formatCacheTTL(nanoseconds: number): string {
  const seconds = Math.round(nanoseconds / 1e9);
  if (seconds < 60) return `${seconds}s`;
  return `${Math.round(seconds / 60)} min`;
}

function kindColor(kind: string): string {
  if (kind === "VACUUM") return "volcano";
  if (kind === "ANALYZE") return "gold";
  if (kind === "SKEW") return "purple";
  return "default";
}

function kindLabel(kind: string): string {
  if (kind === "SKEW") return "DATA SKEW";
  return kind;
}

function severityColor(severity: string): string {
  if (severity === "high") return "red";
  if (severity === "medium") return "orange";
  return "default";
}

function RecommendationCards({ items }: { items: RecommendationItem[] }) {
  const { mode } = useTheme();
  const codeStyle = getCodeBlockStyle(mode);

  if (items.length === 0) {
    return (
      <Card>
        <Empty description="No maintenance recommendations match the current filter" />
      </Card>
    );
  }
  return (
    <>
      {items.map((item) => (
        <Card key={item.id} size="small" style={{ marginBottom: 12 }}>
          <Space wrap align="center" size={[8, 8]}>
            <Tag color={kindColor(item.kind)}>{kindLabel(item.kind)}</Tag>
            <Tag color={severityColor(item.severity)}>{item.severity}</Tag>
            <Link to={tableBrowserPath(item.database, item.schema, item.table)}>
              <span className="mono" style={{ fontSize: 16, fontWeight: 600 }}>
                {item.schema}.{item.table}
              </span>
            </Link>
            <Text type="secondary">Database: {item.database}</Text>
            <Text type="secondary">Impact score: {Math.round(item.score)}</Text>
          </Space>

          <div style={{ marginTop: 12 }}>
            <Text strong>Reason: </Text>
            {item.reason}
          </div>
          <Space wrap size={[8, 8]} style={{ marginTop: 10 }}>
            {item.measurements.map((measurement, index) => (
              <Tag key={`${item.id}-${index}`} style={{ whiteSpace: "normal" }}>
                {measurement.label}: {measurement.value}
              </Tag>
            ))}
          </Space>
          {item.hint && (
            <div style={{ marginTop: 10 }}>
              <Text type="secondary">{item.hint}</Text>
            </div>
          )}
          <pre style={{ ...codeStyle, marginTop: 12, marginBottom: 0 }}>
            {item.suggestion}
          </pre>
        </Card>
      ))}
    </>
  );
}

function ThresholdCard({ thresholds }: { thresholds: RecommendationThresholds }) {
  return (
    <Card size="small" title="Active thresholds" style={{ marginTop: 16 }}>
      <Text type="secondary">
        Configure these values under <span className="mono">recommendations:</span> in
        cloudberry-command-center.yaml. Setting a limit to 0 disables that limit.
      </Text>
      <Descriptions bordered size="small" column={{ xs: 1, sm: 2, md: 3 }} style={{ marginTop: 12 }}>
        <Descriptions.Item label="VACUUM dead tuples">
          ≥ {thresholds.vacuumMinDeadTuples.toLocaleString()} and ≥ {thresholds.vacuumDeadTuplePercent}%
        </Descriptions.Item>
        <Descriptions.Item label="VACUUM bloat">
          ≥ {thresholds.vacuumBloatPercent}%
        </Descriptions.Item>
        <Descriptions.Item label="VACUUM AO hidden rows">
          ≥ {thresholds.vacuumAoInvisiblePercent}%
        </Descriptions.Item>
        <Descriptions.Item label="ANALYZE changed rows">
          ≥ {thresholds.analyzeMinModifiedRows.toLocaleString()} and ≥ {thresholds.analyzeModifiedPercent}%
        </Descriptions.Item>
        <Descriptions.Item label="ANALYZE never-analyzed size">
          ≥ {formatBytes(thresholds.analyzeNeverMinTableBytes)}
        </Descriptions.Item>
        <Descriptions.Item label="Skew coefficient">
          ≥ {thresholds.skewMinCoefficient} with ≥ {thresholds.skewMinRows.toLocaleString()} rows
        </Descriptions.Item>
        <Descriptions.Item label="Snapshot cache">
          {formatCacheTTL(thresholds.cacheTtl)}
        </Descriptions.Item>
      </Descriptions>
    </Card>
  );
}

export default function RecommendationsPage() {
  const [forceTick, setForceTick] = useState(0);
  const [tab, setTab] = useState("ALL");
  const { data, loading, error } = useApi(
    () => getRecommendations(forceTick > 0),
    [forceTick],
  );
  const items = data?.recommendations ?? [];
  const vacuumItems = items.filter((item) => item.kind === "VACUUM");
  const analyzeItems = items.filter((item) => item.kind === "ANALYZE");
  const skewItems = items.filter((item) => item.kind === "SKEW");

  return (
    <div>
      <Space align="center" wrap style={{ marginBottom: 16 }}>
        <Title level={3} style={{ margin: 0 }}>
          Recommendations
        </Title>
        <Button icon={<ReloadOutlined />} onClick={() => setForceTick((value) => value + 1)} loading={loading}>
          Recompute
        </Button>
        {data && (
          <Text type="secondary">
            Generated {new Date(data.generatedAt).toLocaleString()} · scanned {data.scannedTables} tables in{" "}
            {data.durationMs} ms · {data.fromCache ? "cached" : "fresh"}
          </Text>
        )}
      </Space>

      <ErrorAlert error={error} />
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 16 }}
        message="Read-only maintenance suggestions"
        description="These statements are suggestions only and are never executed automatically. Open a table to inspect it before running anything."
      />

      <Spin spinning={loading && !data}>
        {data && (
          <>
            <Row gutter={[16, 16]} style={{ marginBottom: 16 }}>
              <Col xs={12} md={6}>
                <Card>
                  <Statistic title="All suggestions" value={items.length} />
                </Card>
              </Col>
              <Col xs={12} md={6}>
                <Card>
                  <Statistic title="Data skew" value={data.counts.skew} />
                </Card>
              </Col>
              <Col xs={12} md={6}>
                <Card>
                  <Statistic title="ANALYZE" value={data.counts.analyze} />
                </Card>
              </Col>
              <Col xs={12} md={6}>
                <Card>
                  <Statistic title="VACUUM" value={data.counts.vacuum} />
                </Card>
              </Col>
            </Row>

            <Tabs
              activeKey={tab}
              onChange={setTab}
              items={[
                { key: "ALL", label: `All (${items.length})`, children: <RecommendationCards items={items} /> },
                { key: "VACUUM", label: `VACUUM (${data.counts.vacuum})`, children: <RecommendationCards items={vacuumItems} /> },
                { key: "ANALYZE", label: `ANALYZE (${data.counts.analyze})`, children: <RecommendationCards items={analyzeItems} /> },
                { key: "SKEW", label: `Data Skew (${data.counts.skew})`, children: <RecommendationCards items={skewItems} /> },
              ]}
            />
            <ThresholdCard thresholds={data.thresholds} />
          </>
        )}
        {!data && !loading && !error && (
          <Card>
            <Empty description="No recommendation snapshot available" />
          </Card>
        )}
      </Spin>
    </div>
  );
}
