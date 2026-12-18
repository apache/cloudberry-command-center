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
import { Table, Card, Typography, Select, Spin, Space, Button, Tabs, Tag } from "antd";
import { ReloadOutlined, CheckCircleOutlined, ExclamationCircleOutlined } from "@ant-design/icons";
import { useApi } from "../hooks/useApi";
import {
  getExtensions,
  getDatabases,
  getExtensionConsistency,
  type PgExtensionInfo,
  type DatabaseExtensionsInfo,
  type ExtensionConsistencyCheckResult,
} from "../api/client";
import ErrorAlert from "../components/ErrorAlert";
import PXFMonitorPanel from "./PXFMonitorPanel";

const { Title } = Typography;

export default function ExtensionsPage() {
  const [selectedDb, setSelectedDb] = useState<string | undefined>(undefined);

  const databases = useApi(() => getDatabases(), []);
  const extensions = useApi(() => getExtensions(selectedDb), [selectedDb]);
  const consistency = useApi(() => getExtensionConsistency(), []);

  const allExtensions: (PgExtensionInfo & { databaseName: string })[] = [];
  extensions.data?.databases?.forEach((db: DatabaseExtensionsInfo) => {
    db.extensions?.forEach((ext: PgExtensionInfo) => {
      allExtensions.push({ ...ext, databaseName: db.databaseName });
    });
  });

  const consistencyColumns = [
    {
      title: "Extension Name",
      dataIndex: "extensionName",
      key: "extensionName",
      width: 200,
      render: (name: string) => <code>{name}</code>,
    },
    {
      title: "Status",
      dataIndex: "isConsistent",
      key: "isConsistent",
      width: 120,
      render: (consistent: boolean) =>
        consistent ? (
          <Tag icon={<CheckCircleOutlined />} color="green">
            Consistent
          </Tag>
        ) : (
          <Tag icon={<ExclamationCircleOutlined />} color="red">
            Inconsistent
          </Tag>
        ),
    },
    {
      title: "Databases",
      dataIndex: "databases",
      key: "databases",
      width: 300,
      render: (dbs: string[]) => dbs.join(", "),
    },
  ];

  const tabItems = [
    {
      key: "installed",
      label: "Installed Extensions",
      children: (
        <>
          <Card style={{ marginBottom: 16 }}>
            <Space wrap>
              <Select
                placeholder="All databases"
                allowClear
                style={{ width: 250 }}
                value={selectedDb}
                onChange={setSelectedDb}
                loading={databases.loading}
                options={databases.data?.databases?.map((db: string) => ({
                  value: db,
                  label: db,
                }))}
              />
              <Button icon={<ReloadOutlined />} onClick={extensions.refresh}>
                Refresh
              </Button>
            </Space>
          </Card>

          <Card>
            <Spin spinning={extensions.loading}>
              <Table
                dataSource={allExtensions}
                rowKey={(r) => `${r.databaseName}-${r.name}`}
                size="small"
                pagination={{ pageSize: 50, showSizeChanger: true }}
                columns={[
                  { title: "Database", dataIndex: "databaseName", width: 180 },
                  { title: "Extension", dataIndex: "name", width: 200 },
                  {
                    title: "Installed Version",
                    dataIndex: "installedVersion",
                    width: 150,
                  },
                  {
                    title: "Default Version",
                    dataIndex: "defaultVersion",
                    width: 150,
                  },
                  {
                    title: "Description",
                    dataIndex: "comment",
                    ellipsis: true,
                  },
                ]}
              />
            </Spin>
          </Card>
        </>
      ),
    },
    {
      key: "pxf",
      label: "PXF",
      children: <PXFMonitorPanel />,
    },
    {
      key: "consistency",
      label: "Consistency Check",
      children: (
        <>
          <ErrorAlert error={consistency.error} />

          <Card style={{ marginBottom: 16 }}>
            <Space direction="vertical" style={{ width: "100%" }}>
              <div>
                <div style={{ fontSize: 12, color: "#666", marginBottom: 8 }}>
                  Overall Health
                </div>
                {consistency.data?.summary && (
                  <div style={{ display: "flex", gap: 32 }}>
                    <div>
                      <div style={{ fontSize: 24, fontWeight: "bold", color: "#52c41a" }}>
                        {consistency.data.summary.consistentCount}
                      </div>
                      <div style={{ fontSize: 12, color: "#666" }}>Consistent</div>
                    </div>
                    <div>
                      <div style={{ fontSize: 24, fontWeight: "bold", color: "#ff4d4f" }}>
                        {consistency.data.summary.inconsistentCount}
                      </div>
                      <div style={{ fontSize: 12, color: "#666" }}>Inconsistent</div>
                    </div>
                    <div>
                      <div style={{ fontSize: 24, fontWeight: "bold" }}>
                        {consistency.data.summary.totalExtensions}
                      </div>
                      <div style={{ fontSize: 12, color: "#666" }}>Total</div>
                    </div>
                  </div>
                )}
              </div>
              <Button icon={<ReloadOutlined />} onClick={consistency.refresh} loading={consistency.loading}>
                Check Consistency
              </Button>
            </Space>
          </Card>

          <Card>
            <Table
              dataSource={consistency.data?.results}
              rowKey={(r: ExtensionConsistencyCheckResult) => r.extensionName}
              size="small"
              pagination={{ pageSize: 50, showSizeChanger: true }}
              columns={consistencyColumns}
              loading={consistency.loading}
            />
          </Card>
        </>
      ),
    },
  ];

  return (
    <div>
      <Title level={3}>Extensions</Title>
      <ErrorAlert error={databases.error} />
      <ErrorAlert error={extensions.error} />

      <Tabs items={tabItems} />
    </div>
  );
}
