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
import { Alert, Checkbox, Input, Modal, Select, Space, Spin, Table, Tag, Typography } from "antd";
import {
  changeParameter,
  getParameter,
  previewParameter,
  type CurrentParameter,
  type Operation,
  type OperationsStatus,
  type Parameter,
  type ParameterPreview,
} from "../api/client";
import ErrorAlert from "../components/ErrorAlert";
import StartOperationModal from "../components/StartOperationModal";
import { useApi } from "../hooks/useApi";
import { EFFECTS, describeRange, groupInstances, showValue, type ParameterEdit } from "../parameters";

const { Text } = Typography;

function ValueInput({ label, parameter, value, onChange }: {
  label: string;
  parameter: Parameter;
  value: string | null;
  onChange: (value: string | null) => void;
}) {
  const choices = parameter.type === "bool" ? ["on", "off"] : parameter.type === "enum" ? parameter.enum ?? [] : null;
  return (
    <div>
      <Text>{label}</Text>
      <div style={{ display: "flex", flexWrap: "wrap", alignItems: "center", gap: 12 }}>
        {choices ? (
          <Select aria-label={label} style={{ width: 320 }} disabled={value === null} value={value ?? undefined}
            options={choices.map((choice) => ({ value: choice, label: choice }))} onChange={onChange} />
        ) : (
          <Input aria-label={label} className="mono" style={{ width: 320 }} disabled={value === null} value={value ?? ""}
            maxLength={1000} onChange={(event) => onChange(event.target.value)} />
        )}
        <Checkbox checked={value === null} onChange={(event) => onChange(event.target.checked ? null : parameter.default)}>
          Not set, use the default
        </Checkbox>
      </div>
    </div>
  );
}

function Details({ preview }: { preview: ParameterPreview }) {
  const effect = EFFECTS[preview.effect];
  return (
    <div>
      <Space style={{ marginBottom: 8 }}>
        <Text strong>Values</Text>
        <Tag color={effect.color}>{effect.label}</Tag>
      </Space>
      <Table
        size="small"
        rowKey="key"
        pagination={false}
        scroll={{ x: 600, y: 240 }}
        dataSource={groupInstances(preview.instances)}
        columns={[
          { title: "Server", dataIndex: "label", width: 180 },
          { title: "In use", dataIndex: "running", render: (value: string) => <span className="mono">{showValue(value)}</span> },
          {
            title: "In postgresql.conf",
            dataIndex: "file",
            render: (value: string | null, row) => (
              <Space wrap size={4}>
                <span className="mono">{showValue(value)}</span>
                {row.pending && <Tag color="orange">Waits for a restart</Tag>}
              </Space>
            ),
          },
          {
            title: "New",
            key: "new",
            render: (_, row) => (
              <Text strong className="mono">{showValue(row.content === -1 ? preview.new.coordinator : preview.new.segments)}</Text>
            ),
          },
        ]}
      />
    </div>
  );
}

function ParameterForm({ current, edit, status, onStarted, onClose }: {
  current: CurrentParameter;
  edit: ParameterEdit;
  status: OperationsStatus | null;
  onStarted: (operation: Operation) => void;
  onClose: () => void;
}) {
  const { parameter } = current;
  const [values, setValues] = useState(edit.values ?? current.values);
  const [split, setSplit] = useState(values.coordinator !== values.segments);
  return (
    <StartOperationModal<ParameterPreview>
      title={`Change ${parameter.name}`}
      okText="Apply"
      status={status}
      options={(
        <Space direction="vertical" size={8} style={{ width: "100%" }}>
          <Text type="secondary">{parameter.description}</Text>
          <ValueInput
            label={split ? "Segments" : "Value"}
            parameter={parameter}
            value={values.segments}
            onChange={(value) => setValues(split ? { ...values, segments: value } : { coordinator: value, segments: value })}
          />
          {split && (
            <ValueInput label="Coordinator" parameter={parameter} value={values.coordinator}
              onChange={(value) => setValues({ ...values, coordinator: value })} />
          )}
          <Text type="secondary">{describeRange(parameter)}</Text>
          <Checkbox checked={split} onChange={(event) => {
            setSplit(event.target.checked);
            if (!event.target.checked) setValues({ coordinator: values.segments, segments: values.segments });
          }}>
            Use another value on the coordinator
          </Checkbox>
          {current.mixed && !edit.values && (
            <Alert type="warning" showIcon message="The segments have different values now. A change gives all of them the same one." />
          )}
        </Space>
      )}
      previewKey={JSON.stringify(values)}
      loadPreview={async (signal) => {
        // Not for every key that is pressed.
        await new Promise((resolve) => window.setTimeout(resolve, 400));
        signal.throwIfAborted();
        return previewParameter(parameter.name, values, { signal });
      }}
      details={(preview) => <Details preview={preview} />}
      start={(request) => changeParameter(parameter.name, values, request)}
      onStarted={onStarted}
      onClose={onClose}
    />
  );
}

/** Reads a parameter and shows the preview of a change. Mount it only while it is open. */
export default function ParameterModal({ edit, status, onStarted, onClose }: {
  edit: ParameterEdit;
  status: OperationsStatus | null;
  onStarted: (operation: Operation) => void;
  onClose: () => void;
}) {
  const { data, error } = useApi((signal) => getParameter(edit.name, { signal }), [edit.name]);
  if (data) return <ParameterForm current={data} edit={edit} status={status} onStarted={onStarted} onClose={onClose} />;
  return (
    <Modal open title={`Change ${edit.name}`} onCancel={onClose} footer={null}>
      <ErrorAlert error={error} />
      {!error && <Spin tip="Reading the values…"><div style={{ height: 80 }} /></Spin>}
    </Modal>
  );
}
