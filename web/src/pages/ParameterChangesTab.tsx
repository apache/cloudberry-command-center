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

import { Alert, Button, Table, Tooltip, Typography } from "antd";
import dayjs from "dayjs";
import type { ParameterChange, ParameterChanges } from "../api/client";
import OperationPanel, { OperationStateTag } from "../components/OperationPanel";
import { groupInstances, showValue, showValues, type ParameterEdit } from "../parameters";

const { Text } = Typography;

/** Parameters whose new value is not used before a restart. */
export function WaitingForRestart({ changes }: { changes: ParameterChanges | null }) {
  if (changes?.waitingError) {
    return <Alert type="warning" showIcon style={{ marginBottom: 16 }} message="Nobody knows which parameters wait for a restart" description={changes.waitingError} />;
  }
  if (!changes?.waiting.length) return null;
  return (
    <Alert
      type="warning"
      showIcon
      style={{ marginBottom: 16 }}
      message={changes.waiting.length === 1 ? "1 parameter waits for a restart of the database" : `${changes.waiting.length} parameters wait for a restart of the database`}
      description={(
        <>
          <ul style={{ margin: 0, paddingInlineStart: 20, maxHeight: 200, overflow: "auto" }}>
            {changes.waiting.flatMap((parameter) => groupInstances(parameter.instances).map((row) => (
              <li key={parameter.name + row.key}>
                <span className="mono">{parameter.name}</span> ({row.label}): {row.running} now, {row.file === null ? `${showValue(parameter.default)} (default)` : showValue(row.file)} after it
              </li>
            )))}
          </ul>
          <div style={{ marginTop: 8 }}>
            Command Center does not restart the database. Run <Text code copyable>{changes.restartCommand}</Text> on the coordinator host at a quiet time.
          </div>
        </>
      )}
    />
  );
}

/** Why there is no way back, or "". */
export function noWayBack(change: ParameterChange): string {
  if (change.mixed) return "The segments had different values before. gpconfig cannot write them.";
  if (change.state === "running") return "The change still runs.";
  return "";
}

/** The changes so far. A click shows the steps and the output of one. */
export default function ParameterChangesTab({ changes, loading, onEdit }: {
  changes: ParameterChange[];
  loading: boolean;
  /** Opens the preview; absent for users who may not change anything. */
  onEdit?: (edit: ParameterEdit) => void;
}) {
  return (
    <Table<ParameterChange>
      size="small"
      rowKey="id"
      loading={loading}
      dataSource={changes}
      locale={{ emptyText: "Nothing was changed from Command Center yet." }}
      pagination={{ pageSize: 20, hideOnSinglePage: true }}
      scroll={{ x: 1300 }}
      expandable={{ expandRowByClick: true, expandedRowRender: (change) => <OperationPanel id={change.id} /> }}
      columns={[
        { title: "Time", dataIndex: "started", width: 170, render: (value: string) => dayjs(value).format("YYYY-MM-DD HH:mm:ss") },
        { title: "Parameter", dataIndex: "name", width: 220, render: (name: string) => <span className="mono">{name}</span> },
        {
          title: "Old value",
          key: "old",
          width: 190,
          render: (_, change) => <span className="mono">{change.mixed ? "different values on the segments" : showValues(change.old)}</span>,
        },
        { title: "New value", key: "new", width: 190, render: (_, change) => <span className="mono">{showValues(change.new)}</span> },
        { title: "Result", dataIndex: "state", width: 130, render: (state: ParameterChange["state"]) => <OperationStateTag state={state} /> },
        { title: "Changed by", dataIndex: "user", width: 130 },
        { title: "Reason", dataIndex: "reason", ellipsis: true, render: (reason: string) => reason || <Text type="secondary">—</Text> },
        ...(onEdit ? [{
          title: "",
          key: "back",
          width: 110,
          fixed: "right" as const,
          render: (_: unknown, change: ParameterChange) => (
            <Tooltip title={noWayBack(change) || "Shows a preview first"}>
              <Button size="small" disabled={noWayBack(change) !== ""} onClick={(event) => {
                event.stopPropagation();
                onEdit({ name: change.name, values: change.old });
              }}>
                Go back
              </Button>
            </Tooltip>
          ),
        }] : []),
      ]}
    />
  );
}
