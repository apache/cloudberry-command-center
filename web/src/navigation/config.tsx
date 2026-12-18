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

import {
  DashboardOutlined,
  UserOutlined,
  CodeOutlined,
  ClusterOutlined,
  AppstoreOutlined,
  UnlockOutlined,
  AlertOutlined,
  DatabaseOutlined,
  SettingOutlined,
} from "@ant-design/icons";
import { NavigationConfig } from "./types";

/**
 * Navigation structure for the application.
 * 
 * This follows the design from Issue #86:
 * - Navigation groups organize pages by user action, not data source
 * - 6-7 top-level groups with at most 5-6 items each
 * - Detail pages open from lists, not in navigation
 * - Common features (time range, alerts, etc.) go in top bar
 */
export const navigationConfig: NavigationConfig = {
  topBarItems: {
    clusterSwitcher: false, // TODO: #84
    timeRange: false, // TODO: #59
    alerts: false, // TODO: #60
    aiAssistant: false, // TODO: #85
    userMenu: false, // TODO: #46
  },
  groups: [
    {
      key: "overview",
      label: "Overview",
      items: [
        {
          key: "dashboard",
          label: "Dashboard",
          icon: <DashboardOutlined />,
          path: "/",
        },
      ],
    },
    {
      key: "monitoring",
      label: "Monitoring",
      items: [
        {
          key: "queries",
          label: "Queries",
          icon: <CodeOutlined />,
          path: "/queries",
        },
        {
          key: "sessions",
          label: "Sessions",
          icon: <UserOutlined />,
          path: "/sessions",
        },
        {
          key: "locks",
          label: "Locks",
          icon: <UnlockOutlined />,
          path: "/locks",
          planned: true,
        },
        {
          key: "hosts",
          label: "Hosts",
          icon: <ClusterOutlined />,
          path: "/hosts",
        },
        {
          key: "alerts",
          label: "Alerts",
          icon: <AlertOutlined />,
          path: "/alerts",
          planned: true,
        },
      ],
    },
    {
      key: "data",
      label: "Data",
      items: [
        {
          key: "databases",
          label: "Databases & Tables",
          icon: <DatabaseOutlined />,
          path: "/databases",
          planned: true,
        },
        {
          key: "storage",
          label: "Storage",
          icon: <DatabaseOutlined />,
          path: "/storage",
          planned: true,
        },
        {
          key: "sql-editor",
          label: "SQL Editor",
          icon: <CodeOutlined />,
          path: "/sql-editor",
          planned: true,
        },
      ],
    },
    {
      key: "workload",
      label: "Workload",
      items: [
        {
          key: "resource-groups",
          label: "Resource Groups",
          icon: <AppstoreOutlined />,
          path: "/resource-groups",
          planned: true,
        },
        {
          key: "workload-rules",
          label: "Workload Rules",
          icon: <SettingOutlined />,
          path: "/workload-rules",
          planned: true,
        },
      ],
    },
    {
      key: "advisor",
      label: "Advisor",
      items: [
        {
          key: "recommendations",
          label: "Recommendations",
          icon: <AppstoreOutlined />,
          path: "/recommendations",
          planned: true,
        },
        {
          key: "config-advisor",
          label: "Config Advisor",
          icon: <SettingOutlined />,
          path: "/config-advisor",
          planned: true,
        },
      ],
    },
    {
      key: "operations",
      label: "Operations",
      items: [
        {
          key: "cluster",
          label: "Cluster",
          icon: <ClusterOutlined />,
          path: "/cluster",
        },
        {
          key: "configuration",
          label: "Configuration",
          icon: <SettingOutlined />,
          path: "/configuration",
        },
        {
          key: "backups",
          label: "Backups",
          icon: <AppstoreOutlined />,
          path: "/backups",
          planned: true,
        },
        {
          key: "components",
          label: "Components",
          icon: <AppstoreOutlined />,
          path: "/components",
        },
      ],
    },
    {
      key: "admin",
      label: "Admin",
      items: [
        {
          key: "users",
          label: "Users & Roles",
          icon: <UserOutlined />,
          path: "/users",
          planned: true,
        },
        {
          key: "audit-log",
          label: "Audit Log",
          icon: <AppstoreOutlined />,
          path: "/audit-log",
          planned: true,
        },
        {
          key: "settings",
          label: "Settings",
          icon: <SettingOutlined />,
          path: "/settings",
          planned: true,
        },
      ],
    },
  ],
};
