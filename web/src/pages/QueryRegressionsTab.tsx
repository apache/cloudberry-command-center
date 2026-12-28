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
import { Alert, Button, Card, Col, Descriptions, Drawer, Empty, Row, Space, Spin, Table, Tag, Typography } from "antd";
import { ReloadOutlined } from "@ant-design/icons";
import { useApi } from "../hooks/useApi";
import {
  getQueryRegression,
  getQueryRegressions,
  type HistoryQuery,
  type QueryRegression,
  type RegressionPlan,
  type RegressionRuns,
} from "../api/client";
import ErrorAlert from "../components/ErrorAlert";
import PlanText from "../components/PlanText";
import { useTheme } from "../contexts/ThemeContext";
import { compareNullsFirst, formatDuration } from "../format";
import { formatFactor, formatRunTime, metricChanges, planSummary, type MetricChange } from "../regressions";
import { getCodeBlockStyle } from "../theme";
import { formatTime, QueryHistoryDetailDrawer, statKindLabel } from "./QueryHistoryTab";

const { Text, Paragraph } = Typography;

function rowKey(query: QueryRegression): string {
  return `${query.user}/${query.database}/${query.queryId}`;
}

function PlanTag({ query }: { query: QueryRegression }) {
  if (query.newPlanOnly) return <Tag color="orange">New plan</Tag>;
  if (query.planChanged) return <Tag color="orange">Changed</Tag>;
  return <Tag>Same</Tag>;
}

const metricColumns = [
  { title: "Per run", dataIndex: "label", key: "label" },
  { title: "Before", dataIndex: "before", key: "before" },
  { title: "Now", dataIndex: "now", key: "now" },
  {
    title: "Change",
    dataIndex: "change",
    key: "change",
    render: (value: string, metric: MetricChange) =>
      metric.key === "medianSeconds" ? <Text strong>{value}</Text> : value,
  },
];

const planColumns = [
  {
    title: "Plan ID",
    dataIndex: "planId",
    key: "planId",
    render: (value: string) => <span className="mono">{value}</span>,
  },
  { title: "Runs before", key: "oldRuns", render: (_: unknown, plan: RegressionPlan) => plan.baseline.runs.toLocaleString() },
  {
    title: "Median before",
    key: "oldMedian",
    render: (_: unknown, plan: RegressionPlan) => (plan.baseline.runs ? formatRunTime(plan.baseline.medianSeconds) : "—"),
  },
  { title: "Runs now", key: "newRuns", render: (_: unknown, plan: RegressionPlan) => plan.recent.runs.toLocaleString() },
  {
    title: "Median now",
    key: "newMedian",
    render: (_: unknown, plan: RegressionPlan) => (plan.recent.runs ? formatRunTime(plan.recent.medianSeconds) : "—"),
  },
];

function PlanSide({
  title,
  planId,
  runs,
  database,
  onOpen,
}: {
  title: string;
  planId: string;
  runs: RegressionRuns;
  database: string;
  onOpen: (query: HistoryQuery) => void;
}) {
  const { mode } = useTheme();
  const columns = [
    {
      title: "Collected",
      dataIndex: "collectTime",
      key: "collectTime",
      render: (value: string) => <span className="mono" style={{ whiteSpace: "nowrap" }}>{formatTime(value)}</span>,
    },
    {
      title: "Kind",
      key: "kind",
      render: (_: unknown, run: HistoryQuery) =>
        run.statKind === "SK_AGGREGATED" ? `${statKindLabel(run.statKind)} (${run.calls})` : statKindLabel(run.statKind),
    },
    {
      title: "",
      key: "open",
      render: (_: unknown, run: HistoryQuery) => (
        <Button type="link" size="small" onClick={() => onOpen(run)}>
          Details
        </Button>
      ),
    },
  ];
  return (
    <Card size="small" title={title} extra={<span className="mono">{planId}</span>} style={{ height: "100%" }}>
      {runs.planText ? (
        <PlanText text={runs.planText} database={database} style={{ ...getCodeBlockStyle(mode), marginTop: 0, marginBottom: 16 }} />
      ) : (
        <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="No plan text was archived" />
      )}
      <Text strong>Newest runs in the history</Text>
      <Table
        size="small"
        columns={columns}
        dataSource={runs.runs}
        rowKey={(run) => `${run.ssid}-${run.ccnt}-${run.collectTime}`}
        pagination={false}
        style={{ marginTop: 8 }}
        locale={{ emptyText: "These runs are no longer in the archive" }}
      />
    </Card>
  );
}

function RegressionDrawer({ query, onClose }: { query: QueryRegression; onClose: () => void }) {
  const { mode } = useTheme();
  const [run, setRun] = useState<HistoryQuery | null>(null);
  const { data, loading, error } = useApi((signal) => getQueryRegression(query, { signal }), [query]);
  return (
    <Drawer open width="min(1280px, 96vw)" onClose={onClose} title={`Slower query ${query.queryId}`}>
      <Alert type="info" showIcon message={planSummary(query)} style={{ marginBottom: 16 }} />
      <Descriptions bordered size="small" column={{ xs: 1, sm: 2, md: 4, lg: 4, xl: 4, xxl: 4 }} style={{ marginBottom: 16 }}>
        <Descriptions.Item label="User">{query.user}</Descriptions.Item>
        <Descriptions.Item label="Database">{query.database}</Descriptions.Item>
        <Descriptions.Item label="Runs before">{query.baseline.runs.toLocaleString()}</Descriptions.Item>
        <Descriptions.Item label="Runs now">{query.recent.runs.toLocaleString()}</Descriptions.Item>
      </Descriptions>
      <Text strong>Query text, from one of the recent runs</Text>
      <pre style={{ ...getCodeBlockStyle(mode), maxHeight: 160, marginBottom: 16 }}>{query.queryText || "(empty)"}</pre>
      <Row gutter={[16, 16]} style={{ marginBottom: 16 }}>
        <Col xs={24} lg={12}>
          <Table size="small" columns={metricColumns} dataSource={metricChanges(query)} rowKey="key" pagination={false} />
        </Col>
        <Col xs={24} lg={12}>
          <Table size="small" columns={planColumns} dataSource={query.plans} rowKey="planId" pagination={false} />
        </Col>
      </Row>
      <ErrorAlert error={error} />
      <Spin spinning={loading}>
        {data && (
          <Row gutter={[16, 16]}>
            <Col xs={24} lg={12}>
              <PlanSide title="Plan before" planId={data.baselinePlanId} runs={data.baselineRuns} database={data.database} onOpen={setRun} />
            </Col>
            <Col xs={24} lg={12}>
              <PlanSide
                title={data.planChanged ? "Plan now" : "Plan now (same plan)"}
                planId={data.recentPlanId}
                runs={data.recentRuns}
                database={data.database}
                onOpen={setRun}
              />
            </Col>
          </Row>
        )}
      </Spin>
      {run && <QueryHistoryDetailDrawer query={run} onClose={() => setRun(null)} />}
    </Drawer>
  );
}

export default function QueryRegressionsTab() {
  const [selected, setSelected] = useState<QueryRegression | null>(null);
  // The server compares the archive on its own schedule; this only reads the
  // last result. Ask often only until the first one is there.
  const { data, loading, refreshing, error, refresh } = useApi(
    (signal) => getQueryRegressions({ signal }),
    [],
    (current) => (current?.available === false ? 0 : current && !current.report && !current.error ? 3000 : 60000),
  );

  if (data && !data.available) {
    return <Alert type="info" showIcon message="The search for slower queries is not available" description={data.message} />;
  }
  const report = data?.report;
  const settings = data?.settings;

  const columns = [
    {
      title: "Query",
      dataIndex: "queryText",
      key: "queryText",
      ellipsis: true,
      render: (value: string) => (
        <span className="mono truncate" title={value}>
          {value}
        </span>
      ),
    },
    { title: "User", dataIndex: "user", key: "user", width: 120, ellipsis: true },
    { title: "Database", dataIndex: "database", key: "database", width: 130, ellipsis: true },
    {
      title: "Median before",
      key: "before",
      width: 130,
      render: (_: unknown, query: QueryRegression) => formatRunTime(query.baseline.medianSeconds),
    },
    {
      title: "Median now",
      key: "now",
      width: 120,
      sorter: (a: QueryRegression, b: QueryRegression) => compareNullsFirst(a.recent.medianSeconds, b.recent.medianSeconds),
      render: (_: unknown, query: QueryRegression) => formatRunTime(query.recent.medianSeconds),
    },
    {
      title: "Slower",
      dataIndex: "factor",
      key: "factor",
      width: 100,
      sorter: (a: QueryRegression, b: QueryRegression) => compareNullsFirst(a.factor, b.factor),
      render: (value: number) => <Text strong>{formatFactor(value)}</Text>,
    },
    {
      title: "Runs before / now",
      key: "runs",
      width: 150,
      render: (_: unknown, query: QueryRegression) =>
        `${query.baseline.runs.toLocaleString()} / ${query.recent.runs.toLocaleString()}`,
    },
    {
      title: "Plan",
      key: "plan",
      width: 110,
      render: (_: unknown, query: QueryRegression) => <PlanTag query={query} />,
    },
    {
      title: "Actions",
      key: "actions",
      width: 90,
      render: (_: unknown, query: QueryRegression) => (
        <Button type="link" size="small" onClick={() => setSelected(query)}>
          Compare
        </Button>
      ),
    },
  ];

  let emptyText = "No query became slower";
  if (error || (data?.error && !report)) emptyText = "The result could not be loaded";
  else if (data && !report) emptyText = "The first check is running";

  return (
    <div>
      <ErrorAlert error={error} />
      {data?.error && (
        <Alert
          type="warning"
          showIcon
          style={{ marginBottom: 16 }}
          message={report ? "The last check failed; an older result is shown" : "The check failed"}
          description={data.error}
        />
      )}
      <Card
        title={`Slower queries${report ? ` (${report.queries.length}${report.truncated ? "+" : ""})` : ""}`}
        extra={
          <Space>
            {report && <Text type="secondary">Checked {formatTime(report.to)}</Text>}
            <Button icon={<ReloadOutlined />} onClick={refresh} loading={loading || refreshing}>
              Refresh
            </Button>
          </Space>
        }
      >
        {report && settings && (
          <Paragraph type="secondary">
            Runs since {formatTime(report.recentFrom)} compared with the runs from {formatTime(report.baselineFrom)} until
            then. A query is listed when its median run time grew by at least {formatDuration(settings.minSlowdownSeconds)}{" "}
            and to {settings.minFactor} times the old one, with at least {settings.minRuns} runs in both periods. Waiting
            for a table lock or in a resource queue before the start does not count; a wait during execution does and is
            not marked. The archive is checked every {formatDuration(settings.checkIntervalSeconds)}. Queries of gpadmin,
            repl and monitor are left out.
          </Paragraph>
        )}
        {report?.truncated && (
          <Alert
            type="warning"
            showIcon
            style={{ marginBottom: 16 }}
            message={`Only the ${report.queries.length} queries that lose the most time are listed`}
          />
        )}
        <Table
          size="small"
          columns={columns}
          dataSource={report?.queries ?? []}
          rowKey={rowKey}
          loading={(loading && !error) || (data != null && !report && !data.error)}
          scroll={{ x: 1200 }}
          pagination={{ pageSize: 20, hideOnSinglePage: true }}
          locale={{ emptyText: <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={emptyText} /> }}
        />
      </Card>
      {selected && <RegressionDrawer query={selected} onClose={() => setSelected(null)} />}
    </div>
  );
}
