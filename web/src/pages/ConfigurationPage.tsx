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

import { useState, useMemo } from "react";
import { useSearchParams } from "react-router-dom";
import { Table, Card, Typography, Button, Space, Input, Select, Tabs, Tooltip, message } from "antd";
import { ReloadOutlined, CopyOutlined } from "@ant-design/icons";
import { useApi } from "../hooks/useApi";
import { getConfiguration, getParameterChanges, type GpSetting } from "../api/client";
import ErrorAlert from "../components/ErrorAlert";
import OperationPanel from "../components/OperationPanel";
import { useCanEditParameters } from "../hooks/useCan";
import { useOperations } from "../hooks/useOperations";
import { editFromLink, type ParameterEdit } from "../parameters";
import ParameterChangesTab, { WaitingForRestart } from "./ParameterChangesTab";
import ParameterModal from "./ParameterModal";

const { Title } = Typography;

export default function ConfigurationPage() {
  const config = useApi((signal) => getConfiguration({ signal }), []);
  const changes = useApi((signal) => getParameterChanges({ signal }), []);
  const { status, active, refresh: refreshOperations } = useOperations(["parameter-change"]);
  const canEdit = useCanEditParameters();
  // The Config Advisor links here with a change to preview.
  const [query, setQuery] = useSearchParams();
  const [edit, setEdit] = useState<ParameterEdit | null>(() => editFromLink(query));
  const [started, setStarted] = useState("");
  const shown = active?.id ?? started;
  const editable = useMemo(() => new Set(changes.data?.editable), [changes.data?.editable]);
  const closeEdit = () => {
    setEdit(null);
    if (query.has("change")) setQuery({}, { replace: true });
  };
  const refresh = () => {
    config.refresh();
    changes.refresh();
  };
  const [searchText, setSearchText] = useState("");
  const [categoryFilter, setCategoryFilter] = useState<string | undefined>(
    undefined
  );
  const [sourceFilter, setSourceFilter] = useState<string | undefined>(
    undefined
  );

  const copyParameterName = (name: string) => {
    navigator.clipboard.writeText(name)
      .then(() => message.success(`Copied ${name}`))
      .catch(() => message.error("Failed to copy parameter name"));
  };

  // Extract unique categories and sources for filter dropdowns
  const categories = useMemo(() => {
    const cats = new Set<string>();
    config.data?.settings?.forEach((s) => cats.add(s.category));
    return Array.from(cats).sort();
  }, [config.data]);

  const sources = useMemo(() => {
    const srcs = new Set<string>();
    config.data?.settings?.forEach((s) => srcs.add(s.source));
    return Array.from(srcs).sort();
  }, [config.data]);

  // Filter settings based on search and filter criteria
  const filteredSettings = useMemo(() => {
    return (
      config.data?.settings?.filter((setting) => {
        const matchesSearch =
          searchText === "" ||
          setting.name.toLowerCase().includes(searchText.toLowerCase()) ||
          setting.short_desc
            .toLowerCase()
            .includes(searchText.toLowerCase());
        const matchesCategory =
          categoryFilter === undefined || setting.category === categoryFilter;
        const matchesSource =
          sourceFilter === undefined || setting.source === sourceFilter;
        return matchesSearch && matchesCategory && matchesSource;
      }) || []
    );
  }, [config.data?.settings, searchText, categoryFilter, sourceFilter]);

  const editColumn = {
    title: "",
    key: "edit",
    width: 100,
    fixed: "right" as const,
    render: (_: unknown, { name }: GpSetting) => (
      <Tooltip title={editable.has(name) ? "" : "This parameter cannot be changed here. Use gpconfig on the coordinator host."}>
        <Button size="small" disabled={!editable.has(name)} aria-label={`Change ${name}`} onClick={() => setEdit({ name })}>Change</Button>
      </Tooltip>
    ),
  };

  const columns = [
    {
      title: "Parameter Name",
      dataIndex: "name",
      key: "name",
      width: 230,
      fixed: "left" as const,
      render: (name: string) => (
        <div style={{ display: "flex", alignItems: "center", gap: 4, minWidth: 0 }}>
          <code style={{ fontSize: 11, wordBreak: "break-word" }}>{name}</code>
          <Button
            type="text"
            size="small"
            icon={<CopyOutlined />}
            onClick={() => copyParameterName(name)}
            title="Copy parameter name"
            aria-label={`Copy parameter name ${name}`}
            style={{ flexShrink: 0, width: 22, height: 20, minWidth: 22, padding: 0 }}
          />
        </div>
      ),
    },
    {
      title: "Value",
      dataIndex: "setting",
      key: "setting",
      width: 150,
      render: (value: string) => (
        <code style={{ fontSize: 11, wordBreak: "break-word" }}>{value}</code>
      ),
    },
    {
      title: "Unit",
      dataIndex: "unit",
      key: "unit",
      width: 100,
    },
    {
      title: "Category",
      dataIndex: "category",
      key: "category",
      width: 120,
    },
    {
      title: "Description",
      dataIndex: "short_desc",
      key: "short_desc",
      width: 300,
    },
    {
      title: "Default",
      dataIndex: "default_setting",
      key: "default_setting",
      width: 150,
      render: (value: string) => (
        <code style={{ fontSize: 11, wordBreak: "break-word" }}>{value}</code>
      ),
    },
    {
      title: "Source",
      dataIndex: "source",
      key: "source",
      width: 150,
    },
    ...(canEdit ? [editColumn] : []),
  ];

  const parameters = (
    <>
      <Card style={{ marginBottom: 16 }}>
        <Space direction="vertical" style={{ width: "100%" }}>
          <Space wrap>
            <Input
              placeholder="Search parameter name or description..."
              value={searchText}
              onChange={(e) => setSearchText(e.target.value)}
              style={{ width: 300 }}
            />
            <Select
              placeholder="Filter by category"
              allowClear
              style={{ width: 150 }}
              value={categoryFilter}
              onChange={setCategoryFilter}
              options={categories.map((cat) => ({
                label: cat,
                value: cat,
              }))}
            />
            <Select
              placeholder="Filter by source"
              allowClear
              style={{ width: 150 }}
              value={sourceFilter}
              onChange={setSourceFilter}
              options={sources.map((src) => ({
                label: src,
                value: src,
              }))}
            />
            <Button
              icon={<ReloadOutlined />}
              onClick={refresh}
              loading={config.loading || config.refreshing}
            >
              Refresh
            </Button>
          </Space>
          <div style={{ fontSize: 12, color: "#666" }}>
            Showing {filteredSettings.length} of {config.data?.settings?.length || 0} parameters
          </div>
        </Space>
      </Card>

      <Card>
        <Table
          columns={columns}
          dataSource={filteredSettings}
          loading={config.loading}
          pagination={{ pageSize: 50, showSizeChanger: true }}
          rowKey={(record) => record.name}
          scroll={{ x: canEdit ? 1300 : 1200 }}
          size="small"
        />
      </Card>
    </>
  );

  return (
    <div>
      <Title level={3}>Database Configuration</Title>
      <ErrorAlert error={config.error ?? changes.error} />
      <WaitingForRestart changes={changes.data} />
      {shown && (
        <Card
          size="small"
          title="Current change"
          style={{ marginBottom: 16 }}
          extra={!active && <Button size="small" onClick={() => setStarted("")}>Close</Button>}
        >
          <OperationPanel id={shown} onFinished={() => {
            setStarted(shown);
            refreshOperations();
            refresh();
          }} />
        </Card>
      )}
      <Tabs
        items={[
          { key: "parameters", label: "Parameters", children: parameters },
          {
            key: "changes",
            label: `Changes (${changes.data?.changes.length ?? 0})`,
            children: (
              <Card>
                <ParameterChangesTab changes={changes.data?.changes ?? []} loading={changes.loading} onEdit={canEdit ? setEdit : undefined} />
              </Card>
            ),
          },
        ]}
      />
      {edit && canEdit && (
        <ParameterModal
          edit={edit}
          status={status}
          onClose={closeEdit}
          onStarted={(operation) => {
            closeEdit();
            setStarted(operation.id);
            refreshOperations();
            changes.refresh();
          }}
        />
      )}
    </div>
  );
}
