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

import { useState, type FormEvent } from "react";
import { Alert, Button, Card, Input, Space, Typography } from "antd";
import { LockOutlined, UserOutlined } from "@ant-design/icons";
import { ApiError } from "../api/client";
import { useAuth } from "../contexts/AuthContext";
import { useTheme } from "../contexts/ThemeContext";
import { getColors, FONT_UI } from "../theme";

const { Title, Text } = Typography;

export default function LoginPage() {
  const { login } = useAuth();
  const { mode } = useTheme();
  const colors = getColors(mode);
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (!username.trim()) {
      setError("Enter a Cloudberry role name");
      return;
    }
    setLoading(true);
    setError(null);
    try {
      await login(username.trim(), password);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Unable to sign in");
    } finally {
      setLoading(false);
    }
  };

  return (
    <div
      style={{
        minHeight: "100vh",
        display: "flex",
        alignItems: "center",
        justifyContent: "center",
        padding: 24,
        background: colors.bgMain,
      }}
    >
      <Card style={{ width: 400 }} styles={{ body: { padding: 32 } }}>
        <Space direction="vertical" size={6} style={{ width: "100%", marginBottom: 24 }}>
          <Text style={{ color: colors.brandOrange, fontFamily: FONT_UI, fontWeight: 700 }}>
            Apache Cloudberry
          </Text>
          <Title level={2} style={{ margin: 0 }}>
            Sign in
          </Title>
          <Text type="secondary">Command Center</Text>
        </Space>

        <form onSubmit={submit}>
          <Space direction="vertical" size={12} style={{ width: "100%" }}>
            {error && <Alert type="error" showIcon message={error} />}
            <Input
              size="large"
              prefix={<UserOutlined />}
              placeholder="Cloudberry database role"
              value={username}
              onChange={(event) => setUsername(event.target.value)}
              autoFocus
              autoComplete="username"
            />
            <Input.Password
              size="large"
              prefix={<LockOutlined />}
              placeholder="Password"
              value={password}
              onChange={(event) => setPassword(event.target.value)}
              autoComplete="current-password"
            />
            <Button type="primary" size="large" htmlType="submit" loading={loading} block>
              Sign in
            </Button>
          </Space>
        </form>

        <Text type="secondary" style={{ display: "block", marginTop: 20, fontSize: 12 }}>
          Authenticates with the Cloudberry coordinator using your database role. Role membership maps to
          Basic (read-only), Operator (management actions), or Admin permissions.
        </Text>
      </Card>
    </div>
  );
}
