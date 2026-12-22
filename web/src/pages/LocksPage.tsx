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
import type { ReactNode } from "react";
import {
  Alert,
  Button,
  Card,
  Col,
  Empty,
  Input,
  Row,
  Select,
  Space,
  Spin,
  Statistic,
  Table,
  Tag,
  Tree,
  Typography,
  message,
} from "antd";
import { ReloadOutlined, StopOutlined } from "@ant-design/icons";
import { useNavigate } from "react-router-dom";
import { useApi } from "../hooks/useApi";
import {
  getLocks,
  terminateQuery,
  terminateSession,
  type LockDetail,
  type LockTreeNode,
} from "../api/client";
import { reportCancelError } from "../cancelQuery";
import { confirmWithReason } from "../components/confirmWithReason";
import ErrorAlert from "../components/ErrorAlert";
import SessionStateBadge from "../components/SessionStateBadge";
import { useCan } from "../hooks/useCan";

// Locks that are not tied to a database (transaction IDs, virtual XIDs and
// shared catalogs) come back with an empty database name.
const SHARED_LOCK_LABEL = "(cluster-wide)";

const { Title, Text } = Typography;

type LockRow = LockDetail & { rowKey: string };

type TreeItem = {
  key: string;
  title: ReactNode;
  children: TreeItem[];
};

function collectTreeKeys(nodes: LockTreeNode[]): string[] {
  return nodes.flatMap((node) => [
    String(node.sessionId),
    ...collectTreeKeys(node.children),
  ]);
}

function relationLabel(lock: LockDetail): string {
  if (!lock.relation) {
    return lock.lockType;
  }
  return lock.schema ? `${lock.schema}.${lock.relation}` : lock.relation;
}

export default function LocksPage() {
  const navigate = useNavigate();
  const { data, loading, refreshing, error, refresh } = useApi((signal) => getLocks({ signal }), []);
  const canOperate = useCan("operate");
  const [expandedKeys, setExpandedKeys] = useState<string[]>([]);
  const [databaseFilter, setDatabaseFilter] = useState<string | undefined>();
  const [modeFilter, setModeFilter] = useState<string | undefined>();
  const [relationFilter, setRelationFilter] = useState("");

  useEffect(() => {
    setExpandedKeys(data?.tree ? collectTreeKeys(data.tree) : []);
  }, [data]);

  const locks = data?.locks ?? [];
  const databaseOptions = useMemo(
    () =>
      Array.from(new Set(locks.map((lock) => lock.database)))
        .sort()
        .map((database) => ({ label: database || SHARED_LOCK_LABEL, value: database })),
    [locks],
  );
  const modeOptions = useMemo(
    () =>
      Array.from(new Set(locks.map((lock) => lock.mode)))
        .sort()
        .map((mode) => ({ label: mode, value: mode })),
    [locks],
  );
  const filteredLocks: LockRow[] = useMemo(() => {
    const needle = relationFilter.trim().toLowerCase();
    return locks
      .filter((lock) => {
        if (databaseFilter && lock.database !== databaseFilter) return false;
        if (modeFilter && lock.mode !== modeFilter) return false;
        if (
          needle &&
          !relationLabel(lock).toLowerCase().includes(needle) &&
          !lock.lockType.toLowerCase().includes(needle)
        ) {
          return false;
        }
        return true;
      })
      .map((lock, index) => ({
        ...lock,
        rowKey: [
          lock.database,
          lock.segmentId,
          lock.sessionId,
          lock.pid,
          lock.lockType,
          lock.relationOid,
          lock.mode,
          lock.granted,
          lock.virtualTransaction,
          lock.transactionId,
          index,
        ].join("-"),
      }));
  }, [databaseFilter, locks, modeFilter, relationFilter]);

  const handleTerminate = (node: LockTreeNode) => {
    confirmWithReason({
      title: "Terminate Session",
      content: `Terminate session ${node.sessionId} (${node.user}@${node.database})? This cannot be undone.`,
      okText: "Terminate",
      onOk: async (reason) => {
        try {
          await terminateSession(node.sessionId, node.tmId, reason);
          message.success(`Session ${node.sessionId} terminated`);
          refresh();
        } catch (err) {
          message.error(`Failed: ${err instanceof Error ? err.message : String(err)}`);
        }
      },
    });
  };

  const handleCancelQuery = (node: LockTreeNode) => {
    if (!node.queryKey) return;
    const { ssid, ccnt } = node.queryKey;
    confirmWithReason({
      title: "Cancel Query",
      content: `Cancel query ${ssid}/${ccnt} for session ${node.sessionId}?`,
      okText: "Cancel Query",
      onOk: async (reason) => {
        try {
          await terminateQuery(ssid, ccnt, reason);
          message.success("Query cancelled");
          refresh();
        } catch (err) {
          reportCancelError(err, refresh, message);
        }
      },
    });
  };

  const renderNodeTitle = (node: LockTreeNode): ReactNode => (
    <div style={{ display: "flex", flexDirection: "column", gap: 2, padding: "3px 0" }}>
      <Space size={8} wrap>
        <Typography.Link onClick={() => navigate(`/session/${node.sessionId}`)}>
          Session {node.sessionId}
        </Typography.Link>
        <SessionStateBadge state={node.state || "unknown"} />
        <Text type="secondary">
          {node.user}@{node.database} · {node.host}
        </Text>
        {node.blocked && (
          <>
            <Tag color="red">blocked by {node.blockedBySessId}</Tag>
            <Text>
              {node.waitMode && (
                <>
                  waiting for <code>{node.waitMode}</code>
                </>
              )}
              {node.lockedItem && (
                <>
                  {" "}on <code title={node.lockedItem}>{node.lockedItem}</code>
                </>
              )}
              {node.lockedMode && (
                <>
                  {" "}(held: <code>{node.lockedMode}</code>)
                </>
              )}
            </Text>
            <Text type="secondary">waited {node.waitSeconds.toFixed(1)}s</Text>
          </>
        )}
        {node.children.length > 0 && (
          <Tag color="orange">blocking {node.children.length}</Tag>
        )}
      </Space>
      <Space size={2} wrap>
        <Button size="small" type="link" onClick={() => navigate(`/session/${node.sessionId}`)}>
          Session detail
        </Button>
        {canOperate && node.queryKey && node.queryKey.ssid > 0 && (
          <Button size="small" type="link" onClick={() => handleCancelQuery(node)}>
            Cancel query
          </Button>
        )}
        {canOperate && (
          <Button
            size="small"
            type="link"
            danger
            icon={<StopOutlined />}
            onClick={() => handleTerminate(node)}
          >
            Terminate
          </Button>
        )}
      </Space>
      {node.queryText && (
        <Text type="secondary" className="mono" ellipsis={{ tooltip: node.queryText }}>
          {node.queryText.replace(/\s+/g, " ").trim()}
        </Text>
      )}
    </div>
  );

  const toTreeData = (nodes: LockTreeNode[]): TreeItem[] =>
    nodes.map((node) => ({
      key: String(node.sessionId),
      title: renderNodeTitle(node),
      children: toTreeData(node.children),
    }));
  const treeData = toTreeData(data?.tree ?? []);

  const columns = [
    {
      title: "Session",
      dataIndex: "sessionId",
      width: 100,
      render: (value: number) =>
        value > 0 ? (
          <Typography.Link onClick={() => navigate(`/session/${value}`)}>{value}</Typography.Link>
        ) : (
          <Text type="secondary">system</Text>
        ),
      sorter: (a: LockRow, b: LockRow) => a.sessionId - b.sessionId,
    },
    { title: "PID", dataIndex: "pid", width: 90 },
    {
      title: "Database",
      dataIndex: "database",
      width: 130,
      render: (database: string) => database || SHARED_LOCK_LABEL,
      sorter: (a: LockRow, b: LockRow) => a.database.localeCompare(b.database),
    },
    { title: "Segment", dataIndex: "segmentId", width: 90 },
    {
      title: "Relation",
      key: "relation",
      width: 240,
      ellipsis: true,
      render: (_: unknown, lock: LockRow) => (
        <code title={relationLabel(lock)}>{relationLabel(lock)}</code>
      ),
    },
    { title: "Lock Type", dataIndex: "lockType", width: 130, ellipsis: true },
    { title: "Mode", dataIndex: "mode", width: 180, ellipsis: true },
    {
      title: "Status",
      dataIndex: "granted",
      width: 100,
      render: (granted: boolean) => (
        <Tag color={granted ? "green" : "orange"}>{granted ? "Granted" : "Waiting"}</Tag>
      ),
      sorter: (a: LockRow, b: LockRow) => Number(a.granted) - Number(b.granted),
    },
  ];

  return (
    <div>
      <Title level={3}>Locks</Title>
      <ErrorAlert error={error} />

      <Row gutter={[16, 16]} style={{ marginBottom: 16 }}>
        <Col xs={12} md={6}>
          <Card loading={loading}>
            <Statistic title="Blocked Sessions" value={data?.summary.blockedSessions ?? 0} />
          </Card>
        </Col>
        <Col xs={12} md={6}>
          <Card loading={loading}>
            <Statistic title="Blocking Chains" value={data?.summary.blockingChains ?? 0} />
          </Card>
        </Col>
        <Col xs={12} md={6}>
          <Card loading={loading}>
            <Statistic title="Waiting Locks" value={data?.summary.waitingLocks ?? 0} />
          </Card>
        </Col>
        <Col xs={12} md={6}>
          <Card loading={loading}>
            <Statistic title="Total Locks" value={data?.summary.totalLocks ?? 0} />
          </Card>
        </Col>
      </Row>

      <Card
        title="Blocking Tree"
        style={{ marginBottom: 16 }}
        extra={
          <Button icon={<ReloadOutlined />} onClick={refresh} loading={loading || refreshing}>
            Refresh
          </Button>
        }
      >
        <Spin spinning={loading}>
          {(data?.tree ?? []).length === 0 ? (
            <Empty description="No blocked sessions" />
          ) : (
            <Tree
              showLine
              selectable={false}
              treeData={treeData}
              expandedKeys={expandedKeys}
              onExpand={(keys) => setExpandedKeys(keys.map(String))}
            />
          )}
        </Spin>
      </Card>

      <Card title={`Current Locks (${data?.summary.totalLocks ?? 0})`}>
        <Space wrap style={{ marginBottom: 16 }}>
          <Select
            allowClear
            placeholder="Filter by database"
            style={{ width: 180 }}
            value={databaseFilter}
            onChange={(value) => setDatabaseFilter(value)}
            options={databaseOptions}
          />
          <Input
            allowClear
            placeholder="Filter by relation or lock type"
            style={{ width: 260 }}
            value={relationFilter}
            onChange={(event) => setRelationFilter(event.target.value)}
          />
          <Select
            allowClear
            placeholder="Filter by mode"
            style={{ width: 220 }}
            value={modeFilter}
            onChange={(value) => setModeFilter(value)}
            options={modeOptions}
          />
          <Text type="secondary">
            Showing {filteredLocks.length} of {locks.length} lock rows
          </Text>
        </Space>
        {data?.locksTruncated && (
          <Alert
            type="warning"
            showIcon
            style={{ marginBottom: 16 }}
            message={`Only the first ${locks.length} of ${data.summary.totalLocks} locks are listed. Waiting locks are listed first.`}
          />
        )}
        <Table
          rowKey="rowKey"
          columns={columns}
          dataSource={filteredLocks}
          loading={loading}
          size="small"
          pagination={{ pageSize: 50, showSizeChanger: true }}
          scroll={{ x: 1200 }}
        />
      </Card>
    </div>
  );
}
