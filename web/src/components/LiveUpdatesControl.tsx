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

import { Button, Space, Tag, Typography } from "antd";
import { PauseCircleOutlined, PlayCircleOutlined } from "@ant-design/icons";
import { useLiveUpdates, type LiveConnectionStatus } from "../contexts/LiveUpdatesContext";

const { Text } = Typography;

function statusColor(status: LiveConnectionStatus): string {
  if (status === "live") return "green";
  if (status === "offline") return "orange";
  if (status === "paused") return "default";
  return "blue";
}

function statusLabel(status: LiveConnectionStatus): string {
  if (status === "live") return "Live";
  if (status === "offline") return "Reconnecting";
  if (status === "paused") return "Paused";
  return "Connecting";
}

export default function LiveUpdatesControl() {
  const { paused, status, lastEventAt, togglePaused } = useLiveUpdates();

  return (
    <Space size={4} align="center">
      <Button
        size="small"
        type={paused ? "default" : "primary"}
        icon={paused ? <PlayCircleOutlined /> : <PauseCircleOutlined />}
        onClick={togglePaused}
        aria-label={paused ? "Resume live updates" : "Pause live updates"}
      >
        {paused ? "Resume live" : "Pause live"}
      </Button>
      <Tag color={statusColor(status)}>{statusLabel(status)}</Tag>
      {lastEventAt && (
        <Text type="secondary" style={{ fontSize: 12 }}>
          updated {new Date(lastEventAt).toLocaleTimeString()}
        </Text>
      )}
    </Space>
  );
}
