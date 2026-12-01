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

import { Tag } from "antd";
import { useTheme } from "../contexts/ThemeContext";
import { getQueryStatusColors } from "../theme";

interface Props {
  status: string;
}

export default function QueryStatusBadge({ status }: Props) {
  const { mode } = useTheme();
  const colors = getQueryStatusColors(mode);
  const normalized = status.toLowerCase().replace(/query_status_/i, "");
  const color = colors[normalized] ?? colors["idle"];
  return <Tag color={color}>{normalized || "unknown"}</Tag>;
}
