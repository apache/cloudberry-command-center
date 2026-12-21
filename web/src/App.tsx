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

import { Navigate, Routes, Route } from "react-router-dom";
import { Spin } from "antd";
import Layout from "./components/Layout";
import RequireRole from "./components/RequireRole";
import { useAuth } from "./contexts/AuthContext";
import { LiveUpdatesProvider } from "./contexts/LiveUpdatesContext";
import LoginPage from "./pages/LoginPage";
import AuditLogPage from "./pages/AuditLogPage";
import UsersRolesPage from "./pages/UsersRolesPage";
import SettingsPage from "./pages/SettingsPage";
import AlertsPage from "./pages/AlertsPage";
import SqlEditorPage from "./pages/SqlEditorPage";
import WorkloadPage from "./pages/WorkloadPage";
import WorkloadRulesPage from "./pages/WorkloadRulesPage";
import DashboardPage from "./pages/DashboardPage";
import SessionsPage from "./pages/SessionsPage";
import SessionDetailPage from "./pages/SessionDetailPage";
import LocksPage from "./pages/LocksPage";
import QueriesPage from "./pages/QueriesPage";
import QueryDetailPage from "./pages/QueryDetailPage";
import ExtensionsPage from "./pages/ExtensionsPage";
import PXFPage from "./pages/PXFPage";
import HostsPage from "./pages/HostsPage";
import PidProcInfoPage from "./pages/PidProcInfoPage";
import ClusterPage from "./pages/ClusterPage";
import MaintenancePage from "./pages/MaintenancePage";
import ConfigurationPage from "./pages/ConfigurationPage";
import StoragePage from "./pages/StoragePage";
import DatabasesPage from "./pages/DatabasesPage";
import RecommendationsPage from "./pages/RecommendationsPage";
import ConfigAdvisorPage from "./pages/ConfigAdvisorPage";
import BackupsPage from "./pages/BackupsPage";

export default function App() {
  const { loading, user } = useAuth();
  if (loading) {
    return (
      <div style={{ minHeight: "100vh", display: "flex", alignItems: "center", justifyContent: "center" }}>
        <Spin size="large" />
      </div>
    );
  }
  if (!user) {
    return <LoginPage />;
  }
  return (
    <LiveUpdatesProvider>
      <Routes>
      <Route element={<Layout />}>
        <Route path="/" element={<DashboardPage />} />
        <Route path="/sessions" element={<SessionsPage />} />
        <Route path="/session/:sessId" element={<SessionDetailPage />} />
        <Route path="/locks" element={<LocksPage />} />
        <Route path="/queries" element={<QueriesPage />} />
        <Route path="/query/:ssid/:ccnt" element={<QueryDetailPage />} />
        <Route path="/cluster" element={<ClusterPage />} />
        <Route path="/maintenance" element={<MaintenancePage />} />
        <Route path="/configuration" element={<ConfigurationPage />} />
        <Route path="/storage" element={<StoragePage />} />
        <Route path="/databases" element={<DatabasesPage />} />
        <Route path="/recommendations" element={<RecommendationsPage />} />
        <Route path="/config-advisor" element={<ConfigAdvisorPage />} />
        <Route path="/backups" element={<BackupsPage />} />
        <Route path="/audit-log" element={<RequireRole role="admin"><AuditLogPage /></RequireRole>} />
        <Route path="/users" element={<RequireRole role="admin"><UsersRolesPage /></RequireRole>} />
        <Route path="/settings" element={<RequireRole role="admin"><SettingsPage /></RequireRole>} />
        <Route path="/alerts" element={<AlertsPage />} />
        <Route path="/sql-editor" element={<SqlEditorPage />} />
        <Route path="/resource-groups" element={<WorkloadPage />} />
        <Route path="/workload-rules" element={<WorkloadRulesPage />} />
        <Route path="/hosts" element={<HostsPage />} />
        <Route path="/procfs/pid-proc-info" element={<PidProcInfoPage />} />
        <Route path="/components" element={<Navigate to="/extensions" replace />} />
        <Route path="/extensions" element={<ExtensionsPage />} />
        <Route path="/pxf" element={<PXFPage />} />
        </Route>
      </Routes>
    </LiveUpdatesProvider>
  );
}
