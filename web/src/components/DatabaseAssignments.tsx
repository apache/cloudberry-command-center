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
import { Alert, Button, Card, Form, Modal, Select, Space, Table, Tag, Tooltip, Typography } from "antd";
import { PlusOutlined } from "@ant-design/icons";
import type { DatabaseAssignment, ResourceGroupInfo } from "../api/client";
import { applicationOptions, canChangeAssignment, runAsRoles } from "../resourceGroups";
import type { ResourceGroupTarget } from "./ResourceGroupChangeModal";

const { Paragraph, Text } = Typography;

/** Shows how one application can use another group. Command Center changes nothing for it. */
function ApplicationHelp({ groups, onClose }: { groups: ResourceGroupInfo[]; onClose: () => void }) {
  const [login, setLogin] = useState<string>();
  const [runAs, setRunAs] = useState<string>();
  const roles = runAsRoles(groups);
  const logins = groups.flatMap((group) => group.roles).filter((role) => role.canLogin && !role.superuser);
  const text = login && runAs && login !== runAs ? applicationOptions(login, runAs) : null;
  return (
    <Modal open title="Another group for one application" width={680} footer={<Button type="primary" onClick={onClose}>Close</Button>} onCancel={onClose}>
      <Paragraph>
        The database does not choose a group by application name. The application can ask for another role when it
        connects. Its queries then run with the resource group and the rights of that role.
      </Paragraph>
      <Form layout="vertical">
        <Form.Item label="Role that the application logs in with">
          <Select
            showSearch
            value={login}
            onChange={(name: string) => {
              setLogin(name);
              if (name === runAs) setRunAs(undefined);
            }}
            options={logins.map((role) => ({ value: role.name, label: role.name }))}
          />
        </Form.Item>
        <Form.Item label="Role to run as">
          <Select
            showSearch
            value={runAs}
            onChange={setRunAs}
            options={roles.filter((role) => role.name !== login).map((role) => ({ value: role.name, label: `${role.name} (group ${role.group})` }))}
          />
        </Form.Item>
      </Form>
      {text && (
        <>
          <Text strong>1. Run this SQL once, if the role is not a member yet</Text>
          <Paragraph copyable={{ text: text.grant }} className="mono">{text.grant}</Paragraph>
          <Text strong>2. Add one of these to the application</Text>
          <Paragraph copyable={{ text: text.pgoptions }} className="mono">{text.pgoptions}</Paragraph>
          <Paragraph copyable={{ text: text.url }} className="mono">{text.url}</Paragraph>
          <Text type="secondary">
            The first is an environment variable for psql and other programs that use libpq. The second is a parameter
            of a connection URL.
          </Text>
        </>
      )}
    </Modal>
  );
}

/** Roles that use another resource group in some databases. */
export default function DatabaseAssignments({ assignments, groups, onChange }: {
  assignments: DatabaseAssignment[];
  groups: ResourceGroupInfo[];
  /** Missing when the user cannot make changes. */
  onChange?: (target: ResourceGroupTarget) => void;
}) {
  const [showHelp, setShowHelp] = useState(false);
  const broken = assignments.filter((item) => item.problem);
  return (
    <Card
      style={{ marginTop: 16 }}
      title="Groups per database"
      extra={(
        <Space wrap>
          <Button onClick={() => setShowHelp(true)}>For one application</Button>
          {onChange && (
            <Button icon={<PlusOutlined />} onClick={() => onChange({ action: "assign-database" })}>Assign in a database</Button>
          )}
        </Space>
      )}
    >
      <Text type="secondary">
        A role can use another group in one database. Its new sessions there run as a role of that group, which is
        decided before a query starts.
      </Text>
      {broken.length > 0 && (
        <Alert
          type="warning"
          showIcon
          style={{ marginTop: 12 }}
          message={`${broken.length} of these settings ${broken.length === 1 ? "has" : "have"} no effect`}
          description="The sessions run in the normal group of their role."
        />
      )}
      <Table<DatabaseAssignment>
        size="small"
        style={{ marginTop: 12 }}
        rowKey={(item) => JSON.stringify([item.role, item.database])}
        dataSource={assignments}
        pagination={{ pageSize: 20, hideOnSinglePage: true }}
        scroll={{ x: 800 }}
        locale={{ emptyText: "Every role uses its own group in all databases." }}
        columns={[
          { title: "Role", dataIndex: "role", render: (value: string) => value ? <span className="mono">{value}</span> : <Text type="secondary">all roles</Text> },
          { title: "Database", dataIndex: "database", render: (value: string) => value ? <span className="mono">{value}</span> : <Text type="secondary">all databases</Text> },
          { title: "Runs as", dataIndex: "runAs", render: (value: string) => <span className="mono">{value}</span> },
          {
            title: "Resource group",
            dataIndex: "group",
            render: (value: string, item) => item.problem
              ? <Space size={4}><Tag color="orange">no effect</Tag><Text type="secondary">{item.problem}</Text></Space>
              : <span className="mono">{value || "—"}</span>,
          },
          ...(onChange ? [{
            title: "Actions",
            key: "actions",
            width: 170,
            render: (_: unknown, item: DatabaseAssignment) => canChangeAssignment(item) ? (
              <Space size={4}>
                <Button size="small" onClick={() => onChange({ action: "assign-database", assignment: item })}>Change</Button>
                <Button size="small" danger onClick={() => onChange({ action: "unassign-database", assignment: item })}>Remove</Button>
              </Space>
            ) : <Tooltip title="Only settings of one role in one database can be changed here."><Text type="secondary">change with SQL</Text></Tooltip>,
          }] : []),
        ]}
      />
      {showHelp && <ApplicationHelp groups={groups} onClose={() => setShowHelp(false)} />}
    </Card>
  );
}
