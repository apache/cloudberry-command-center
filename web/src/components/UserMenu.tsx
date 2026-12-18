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

import { Button, Dropdown, Tag, Tooltip, message } from "antd";
import { DownOutlined, LogoutOutlined, UserOutlined } from "@ant-design/icons";
import { useAuth } from "../contexts/AuthContext";

export default function UserMenu() {
  const { enabled, user, logout } = useAuth();
  if (!enabled || !user) return null;

  return (
    <Dropdown
      trigger={["click"]}
      menu={{
        items: [
          {
            key: "identity",
            label: `${user.username} · ${user.role}`,
            disabled: true,
          },
          { type: "divider" },
          { key: "logout", label: "Sign out", icon: <LogoutOutlined /> },
        ],
        onClick: async ({ key }) => {
          if (key !== "logout") return;
          try {
            await logout();
          } catch (err) {
            message.error(`Sign out failed: ${err instanceof Error ? err.message : String(err)}`);
          }
        },
      }}
    >
      <Tooltip title="Account menu">
        <Button type="text" size="small">
          <UserOutlined />
          <span>{user.username}</span>
          <Tag color={user.role === "admin" ? "gold" : user.role === "operator" ? "blue" : "default"}>
            {user.role}
          </Tag>
          <DownOutlined style={{ fontSize: 10 }} />
        </Button>
      </Tooltip>
    </Dropdown>
  );
}
