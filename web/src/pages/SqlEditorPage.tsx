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
import {
  Alert,
  Button,
  Card,
  Modal,
  Select,
  Space,
  Switch,
  Table,
  Tag,
  Tooltip,
  Typography,
  message,
} from "antd";
import { DownloadOutlined, PlayCircleOutlined, ReloadOutlined } from "@ant-design/icons";
import Editor from "react-simple-code-editor";
import Prism from "prismjs";
import "prismjs/components/prism-sql";
import dayjs from "dayjs";
import {
  executeSql,
  getSqlHistory,
  getSqlMeta,
  type SqlExecuteResult,
  type SqlExplainMode,
  type SqlHistoryEntry,
} from "../api/client";
import { useApi } from "../hooks/useApi";
import ErrorAlert from "../components/ErrorAlert";
import PlanText from "../components/PlanText";
import { useTheme } from "../contexts/ThemeContext";
import { getColors } from "../theme";

const { Title, Text } = Typography;

type ResultRow = { key: number; values: unknown[] };

function formatHistoryTime(value: string): string {
  const parsed = dayjs(value);
  return parsed.isValid() ? parsed.format("YYYY-MM-DD HH:mm:ss") : value;
}

function formatCell(value: unknown) {
  if (value === null || value === undefined) return <Text type="secondary">NULL</Text>;
  if (typeof value === "object") {
    return <span className="mono">{JSON.stringify(value)}</span>;
  }
  return <span className="mono">{String(value)}</span>;
}

function csvCell(value: unknown): string {
  if (value === null || value === undefined) return "";
  let text = typeof value === "object" ? JSON.stringify(value) : String(value);
  // Spreadsheet apps run cells that start with these characters as formulas.
  if (typeof value === "string" && /^[=+\-@\t\r]/.test(text)) text = `'${text}`;
  if (/[",\r\n]/.test(text)) return `"${text.replace(/"/g, '""')}"`;
  return text;
}

function downloadCsv(result: SqlExecuteResult) {
  const rows = [result.columns.map(csvCell).join(",")];
  for (const row of result.rows) rows.push(row.map(csvCell).join(","));
  const blob = new Blob(["\ufeff", rows.join("\r\n") + "\r\n"], { type: "text/csv;charset=utf-8" });
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = `query-result-${Date.now()}.csv`;
  document.body.appendChild(link);
  link.click();
  link.remove();
  URL.revokeObjectURL(url);
}

export default function SqlEditorPage() {
  const { mode } = useTheme();
  const colors = getColors(mode);
  const metaApi = useApi((signal) => getSqlMeta({ signal }), []);
  const historyApi = useApi((signal) => getSqlHistory({ signal }), []);
  const meta = metaApi.data;
  const [sql, setSql] = useState("SELECT current_database(), current_user, now();\n");
  const [database, setDatabase] = useState("");
  const [limit, setLimit] = useState(200);
  const [allowWrite, setAllowWrite] = useState(false);
  const [running, setRunning] = useState<SqlExplainMode | null>(null);
  const [result, setResult] = useState<SqlExecuteResult | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!meta) return;
    if (!database || !meta.databases.includes(database)) {
      setDatabase(meta.databases.includes(meta.defaultDatabase) ? meta.defaultDatabase : (meta.databases[0] ?? ""));
    }
    if (limit > meta.maxRows) setLimit(meta.maxRows);
  }, [database, limit, meta]);

  useEffect(() => {
    if (!meta?.canWrite) setAllowWrite(false);
  }, [meta?.canWrite]);

  const limitOptions = useMemo(() => {
    const max = meta?.maxRows ?? 500;
    return Array.from(new Set([100, 250, 500, 1000, max].filter((value) => value > 0 && value <= max)))
      .sort((left, right) => left - right);
  }, [meta?.maxRows]);

  const history = historyApi.data?.entries ?? [];
  const resultRows = useMemo<ResultRow[]>(
    () => (result?.rows ?? []).map((values, index) => ({ key: index, values })),
    [result],
  );
  const resultColumns = useMemo(
    () => (result?.columns ?? []).map((name, index) => ({
      title: name,
      key: index,
      render: (_: unknown, record: ResultRow) => formatCell(record.values[index]),
    })),
    [result],
  );

  const runQuery = async (explain: SqlExplainMode) => {
    if (!database) {
      message.warning("Select a database first");
      return;
    }
    if (!sql.trim()) {
      message.warning("Enter a SQL statement");
      return;
    }
    setRunning(explain);
    setError(null);
    try {
      const response = await executeSql({ database, sql, explain, allowWrite, limit });
      setResult(response);
      historyApi.refresh();
      if (response.explain === "none" && response.columns.length === 0) {
        message.success(response.commandTag || "Command completed");
      }
    } catch (err) {
      setResult(null);
      setError(err instanceof Error ? err.message : String(err));
      historyApi.refresh();
    } finally {
      setRunning(null);
    }
  };

  const explainAnalyze = () => {
    Modal.confirm({
      title: "Run EXPLAIN ANALYZE?",
      content:
        "EXPLAIN ANALYZE executes the statement, not just plans it. Write statements are blocked in the default read-only transaction.",
      okText: "Run EXPLAIN ANALYZE",
      onOk: () => runQuery("analyze"),
    });
  };

  const toggleWrite = (checked: boolean) => {
    if (!checked) {
      setAllowWrite(false);
      return;
    }
    Modal.confirm({
      title: "Enable write mode?",
      content:
        "Write mode commits successful statements. Only roles in sql_editor.write_roles are allowed to enable it.",
      okText: "Enable write mode",
      okButtonProps: { danger: true },
      onOk: () => setAllowWrite(true),
    });
  };

  const loadHistoryEntry = (entry: SqlHistoryEntry) => {
    setSql(entry.sql);
    setDatabase(entry.database);
    setAllowWrite(false);
    setResult(null);
    setError(null);
  };

  const planText = result?.explain !== "none"
    ? (result?.rows ?? []).map((row) => String(row[0] ?? "")).join("\n")
    : "";

  return (
    <div>
      <Space align="center" wrap style={{ marginBottom: 16 }}>
        <Title level={3} style={{ margin: 0 }}>SQL Editor</Title>
        <Button icon={<ReloadOutlined />} loading={metaApi.loading || historyApi.loading}
          onClick={() => { metaApi.refresh(); historyApi.refresh(); }}>Refresh</Button>
        {meta && (
          <Text type="secondary">
            statement timeout {meta.statementTimeoutSeconds}s · max {meta.maxRows} rows
          </Text>
        )}
      </Space>
      <ErrorAlert error={metaApi.error} />
      {meta && !meta.enabled && (
        <Alert type="warning" showIcon style={{ marginBottom: 16 }}
          message="SQL editor is disabled" description="Set sql_editor.enabled: true in the config and restart." />
      )}
      {meta && (
        <Alert
          type="info"
          showIcon
          style={{ marginBottom: 16 }}
          message="Statements run with the configured coordinator database account"
          description={`UI roles gate editor access (allowed: ${meta.allowedRoles.join(", ") || "—"}) and write mode, but database object privileges come from coordinator_connection.user. Read and write statements are recorded in the Audit Log.`}
        />
      )}

      <Card style={{ marginBottom: 16 }}>
        <Space wrap style={{ marginBottom: 12 }}>
          <Text strong>Database</Text>
          <Select
            showSearch
            optionFilterProp="label"
            style={{ width: 200 }}
            value={database || undefined}
            onChange={setDatabase}
            options={(meta?.databases ?? []).map((name) => ({ value: name, label: name }))}
          />
          <Text strong>Row limit</Text>
          <Select
            style={{ width: 100 }}
            value={limit}
            onChange={setLimit}
            options={limitOptions.map((value) => ({ value, label: value }))}
          />
          <Tooltip title={meta?.canWrite ? "Enable write statements; successful queries commit" : "Your role cannot enable write mode"}>
            <Space size={4}>
              <Switch checked={allowWrite} disabled={!meta?.canWrite} onChange={toggleWrite} />
              <Text>Allow writes</Text>
            </Space>
          </Tooltip>
          {meta && <Tag color={meta.canWrite ? "blue" : "default"}>{meta.canWrite ? "Write allowed" : "Read-only role"}</Tag>}
        </Space>

        {allowWrite && (
          <Alert
            type="warning"
            showIcon
            style={{ marginBottom: 12 }}
            message="Write mode is enabled"
            description="Successful statements will COMMIT. Use only when you intend to change data or schema."
          />
        )}

        <div
          className="sql-editor-surface"
          style={{
            border: `1px solid ${colors.border}`,
            borderRadius: 4,
            background: colors.bgCode,
            overflow: "auto",
            fontFamily: "ui-monospace, SFMono-Regular, Menlo, Consolas, monospace",
            fontSize: 13,
            lineHeight: "20px",
            minHeight: 190,
          }}
        >
          <Editor
            value={sql}
            onValueChange={setSql}
            highlight={(code) => Prism.highlight(code, Prism.languages.sql!, "sql")}
            padding={12}
            textareaId="sql-editor-textarea"
            style={{ minHeight: 190, color: colors.textPrimary }}
            onKeyDown={(event) => {
              if ((event.metaKey || event.ctrlKey) && event.key === "Enter") {
                event.preventDefault();
                void runQuery("none");
              }
            }}
          />
        </div>

        <Space wrap style={{ marginTop: 12 }}>
          <Button type="primary" icon={<PlayCircleOutlined />} loading={running === "none"}
            disabled={!meta?.enabled || running !== null} onClick={() => runQuery("none")}>
            Run <span style={{ opacity: 0.72 }}>(⌘/Ctrl+Enter)</span>
          </Button>
          <Button loading={running === "plan"} disabled={!meta?.enabled || running !== null}
            onClick={() => runQuery("plan")}>Explain</Button>
          <Button loading={running === "analyze"} disabled={!meta?.enabled || running !== null}
            onClick={explainAnalyze}>Explain Analyze</Button>
        </Space>

        {error && <Alert type="error" showIcon style={{ marginTop: 12 }} message="Query failed" description={error} />}
      </Card>

      {result && (
        <Card
          style={{ marginBottom: 16 }}
          title={result.explain === "none" ? "Result" : result.explain === "plan" ? "Execution plan" : "Execution plan (analyze)"}
          extra={(
            <Space wrap>
              <Tag color={result.readOnly ? "green" : "orange"}>{result.readOnly ? "read-only" : "write mode"}</Tag>
              <Text type="secondary" style={{ fontSize: 12 }}>
                {result.rowCount} rows{result.truncated ? ` (limited to ${result.limit})` : ""} · {result.durationMs} ms
              </Text>
              <Button size="small" icon={<DownloadOutlined />} onClick={() => downloadCsv(result)}>Export CSV</Button>
            </Space>
          )}
        >
          {result.explain !== "none" ? (
            <>
              <PlanText text={planText} database={result.database} style={{ whiteSpace: "pre-wrap", margin: 0 }} />
              {result.truncated && <Text type="warning">Plan output was truncated at the row limit.</Text>}
            </>
          ) : result.columns.length > 0 ? (
            <Table
              size="small"
              dataSource={resultRows}
              columns={resultColumns}
              pagination={resultRows.length > 50 ? { pageSize: 50, showSizeChanger: false } : false}
              scroll={{ x: Math.max(800, result.columns.length * 140) }}
              rowKey="key"
            />
          ) : (
            <Alert type="success" showIcon message="Command completed" description={result.commandTag} />
          )}
        </Card>
      )}

      <Card
        title={`Your query history (${history.length})`}
        extra={<Button size="small" icon={<ReloadOutlined />} loading={historyApi.loading || historyApi.refreshing} onClick={historyApi.refresh}>Refresh</Button>}
      >
        <ErrorAlert error={historyApi.error} />
        <Table<SqlHistoryEntry>
          size="small"
          dataSource={history}
          rowKey="id"
          loading={historyApi.loading}
          pagination={history.length > 10 ? { pageSize: 10, showSizeChanger: false } : false}
          scroll={{ x: 1000 }}
          locale={{ emptyText: "No query history yet" }}
          columns={[
            {
              title: "Time",
              dataIndex: "executedAt",
              key: "executedAt",
              width: 180,
              render: (value: string) => (
                <span className="mono" style={{ fontSize: 12, whiteSpace: "nowrap" }}>
                  {formatHistoryTime(value)}
                </span>
              ),
            },
            { title: "Database", dataIndex: "database", key: "database", width: 120 },
            {
              title: "SQL",
              dataIndex: "sql",
              key: "sql",
              render: (value: string) => (
                <span className="mono" title={value}>
                  {value.replace(/\s+/g, " ").slice(0, 150)}{value.length > 150 ? "…" : ""}
                </span>
              ),
            },
            {
              title: "Mode",
              key: "mode",
              width: 110,
              render: (_: unknown, record: SqlHistoryEntry) => (
                <Tag color={record.readOnly ? "green" : "orange"}>
                  {record.readOnly ? "read-only" : "write"}
                  {record.explain !== "none" ? ` · ${record.explain}` : ""}
                </Tag>
              ),
            },
            {
              title: "Status",
              key: "status",
              width: 110,
              render: (_: unknown, record: SqlHistoryEntry) => (
                <Tooltip title={record.error}>
                  <Tag color={record.success ? "green" : "red"}>{record.success ? "OK" : "Failed"}</Tag>
                </Tooltip>
              ),
            },
            {
              title: "Rows",
              dataIndex: "rowCount",
              key: "rowCount",
              width: 80,
              render: (value: number, record: SqlHistoryEntry) => `${value}${record.truncated ? "+" : ""}`,
            },
            {
              title: "",
              key: "load",
              width: 70,
              render: (_: unknown, record: SqlHistoryEntry) => (
                <Button size="small" type="link" onClick={() => loadHistoryEntry(record)}>Load</Button>
              ),
            },
          ]}
        />
      </Card>
    </div>
  );
}
