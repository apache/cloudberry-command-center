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

import { useMemo } from "react";
import { Link } from "react-router-dom";
import { Card, Space, Typography } from "antd";
import { SafetyCertificateOutlined } from "@ant-design/icons";
import { useApi } from "../hooks/useApi";
import { useLiveRefresh } from "../hooks/useLiveRefresh";
import { useTimeRange } from "../contexts/TimeRangeContext";
import { useTheme } from "../contexts/ThemeContext";
import {
  getAlerts,
  getClusterHealth,
  getClusterXIDAge,
  getLocks,
  getMetricsTrend,
  getSessionStats,
  getWorkloadQueues,
  getWorkloadRules,
  type AlertsResponse,
  type WorkloadQueuesResponse,
  type WorkloadRulesResponse,
  type XIDAgeResponse,
} from "../api/client";
import ErrorAlert from "../components/ErrorAlert";
import DashboardFlow from "../components/DashboardFlow";
import { getColors } from "../theme";

const { Title } = Typography;

type StatusLevel = "healthy" | "warning" | "critical" | "unknown";

function normalizeState(state: string): string {
  return state
    .toLowerCase()
    .replace(/session_status_/i, "")
    .replace(/_/g, " ");
}

function valueText(value: number | null | undefined): string {
  return value === null || value === undefined ? "—" : value.toLocaleString();
}

function plural(count: number, singular: string): string {
  return `${count} ${singular}${count === 1 ? "" : "s"}`;
}

function GuardrailCard({
  to,
  title,
  value,
  detail,
  tone,
}: {
  to: string;
  title: string;
  value: string;
  detail: string;
  tone: string;
}) {
  return (
    <Link to={to} className="dashboard-guardrail">
      <div className="dashboard-guardrail-title">{title}</div>
      <div className="dashboard-guardrail-value" style={{ color: tone }}>{value}</div>
      <div className="dashboard-guardrail-detail">{detail}</div>
    </Link>
  );
}

function DashboardGuardrails({
  alerts,
  rules,
  queues,
  xidAge,
}: {
  alerts?: AlertsResponse | null;
  rules?: WorkloadRulesResponse | null;
  queues?: WorkloadQueuesResponse | null;
  xidAge?: XIDAgeResponse | null;
}) {
  const { mode } = useTheme();
  const colors = getColors(mode);
  const alertSummary = alerts?.summary;
  const ruleSummary = rules?.summary;
  const queueWaiters = queues?.supported
    ? queues.queues.reduce((total, queue) => total + (queue.usage?.waiters ?? 0), 0)
    : null;

  const alertTone = alertSummary?.critical
    ? colors.red
    : alertSummary?.warning
      ? colors.yellow
      : alertSummary
        ? colors.green
        : colors.textSecondary;
  const alertValue = alertSummary ? `${alertSummary.active} active` : "—";
  const alertDetail = alerts
    ? alerts.enabled
      ? `${plural(alerts.rules.length, "rule")} · ${alertSummary?.acknowledged ?? 0} acknowledged`
      : "Alerting is disabled"
    : "Loading alert state";

  const ruleTone = ruleSummary
    ? ruleSummary.errors > 0
      ? colors.yellow
      : ruleSummary.enabled > 0
        ? colors.green
        : colors.textSecondary
    : colors.textSecondary;
  const ruleValue = ruleSummary ? plural(ruleSummary.enabled, "rule") + " enabled" : "—";
  const ruleDetail = ruleSummary
    ? `${ruleSummary.dryRun} dry-run · ${ruleSummary.enforce} enforce${ruleSummary.errors > 0 ? ` · ${ruleSummary.errors} errors` : ""}`
    : "Loading workload rules";
  const queueTone = queueWaiters !== null && queueWaiters > 0 ? colors.yellow : queues?.supported ? colors.green : colors.textSecondary;
  const queueValue = queues?.supported
    ? plural(queues.queues.length, "queue")
    : queues
      ? "Not available"
      : "—";
  const queueDetail = queues?.supported
    ? `${queues.mode} mode · ${queueWaiters ?? 0} waiters`
    : queues?.message ?? "Resource queue information is unavailable";
  const xidPercent = xidAge?.maxWraparoundPercent;
  const xidTone = xidPercent === undefined
    ? colors.textSecondary
    : xidPercent >= 50
      ? colors.red
      : xidPercent >= 25
        ? colors.yellow
        : colors.green;
  const xidValue = xidPercent === undefined
    ? "—"
    : xidPercent === 0
      ? "0%"
      : xidPercent < 0.001
        ? `${xidPercent.toFixed(6)}%`
        : `${xidPercent.toFixed(2)}%`;
  const xidDetail = xidAge
    ? `max age ${xidAge.maxXidAge.toLocaleString()} · ${plural(xidAge.databases.length, "database")}`
    : "Loading XID age";

  return (
    <Card
      size="small"
      title={<Space size={8}><SafetyCertificateOutlined style={{ color: colors.textSecondary }} />Guardrails</Space>}
      extra={<span style={{ fontSize: 11, color: colors.textSecondary }}>Alerts · workload rules · resource queues · XID</span>}
    >
      <div className="dashboard-guardrails-grid">
        <GuardrailCard to="/alerts" title="Alerts" value={alertValue} detail={alertDetail} tone={alertTone} />
        <GuardrailCard to="/workload-rules" title="Workload rules" value={ruleValue} detail={ruleDetail} tone={ruleTone} />
        <GuardrailCard to="/resource-groups" title="Resource queues" value={queueValue} detail={queueDetail} tone={queueTone} />
        <GuardrailCard to="/cluster?tab=xid" title="XID age" value={xidValue} detail={xidDetail} tone={xidTone} />
      </div>
    </Card>
  );
}

export default function DashboardPage() {
  const { mode } = useTheme();
  const colors = getColors(mode);
  const { range } = useTimeRange();
  const healthApi = useApi(() => getClusterHealth(), []);
  const trendsApi = useApi(() => getMetricsTrend({ from: range.from, to: range.to }), [range.from, range.to]);
  const sessionsApi = useApi(() => getSessionStats(), []);
  const locksApi = useApi(() => getLocks(), []);
  const alertsApi = useApi(() => getAlerts(), []);
  const rulesApi = useApi(() => getWorkloadRules(), []);
  const queuesApi = useApi(() => getWorkloadQueues(), []);
  const xidAgeApi = useApi(() => getClusterXIDAge(), []);

  const refreshAll = () => {
    healthApi.refresh();
    trendsApi.refresh();
    sessionsApi.refresh();
    locksApi.refresh();
    alertsApi.refresh();
    rulesApi.refresh();
    queuesApi.refresh();
    xidAgeApi.refresh();
  };

  useLiveRefresh(refreshAll);

  const segments = healthApi.data?.segments ?? [];
  const frames = trendsApi.data?.frames ?? [];
  const latestFrame = frames[frames.length - 1];
  const sessionStats = sessionsApi.data?.stats ?? [];
  const activeSessions = sessionStats.find((stat) => normalizeState(stat.state ?? "") === "active")?.count ?? null;
  const activeQueries = latestFrame ? latestFrame.cluster.activeQueries : null;
  const locks = locksApi.data;
  const blockedSessions = locks?.summary.blockedSessions ?? null;
  const waitingLocks = locks?.summary.waitingLocks ?? null;
  const blockingChains = locks?.summary.blockingChains ?? null;
  const alertsSummary = alertsApi.data?.summary;
  const activeAlerts = alertsSummary?.active ?? null;
  const queueWaiters = queuesApi.data?.supported
    ? queuesApi.data.queues.reduce((total, queue) => total + (queue.usage?.waiters ?? 0), 0)
    : null;

  const downCount = segments.filter((segment) => segment.status !== "u").length;
  const notSyncCount = segments.filter((segment) => segment.content >= 0 && segment.mode !== "s").length;
  const segmentHostCount = new Set(segments.filter((segment) => segment.content >= 0).map((segment) => segment.hostname)).size;
  const segmentCount = segments.filter((segment) => segment.content >= 0).length;
  const standby = segments.find((segment) => segment.content < 0 && segment.role === "m");
  const standbyHealthy = standby ? standby.status === "u" && standby.mode === "s" : true;

  const statusKnown = Boolean(healthApi.data && alertsApi.data && locksApi.data);
  let level: StatusLevel = "unknown";
  if (statusKnown) {
    if ((alertsSummary?.critical ?? 0) > 0 || downCount > 0) level = "critical";
    else if ((alertsSummary?.warning ?? 0) > 0 || notSyncCount > 0 || !standbyHealthy || (blockedSessions ?? 0) > 0 || (blockingChains ?? 0) > 0) level = "warning";
    else level = "healthy";
  }

  const issues = useMemo(() => {
    const result: string[] = [];
    if ((alertsSummary?.critical ?? 0) > 0) result.push(plural(alertsSummary?.critical ?? 0, "critical alert"));
    if ((alertsSummary?.warning ?? 0) > 0) result.push(plural(alertsSummary?.warning ?? 0, "warning alert"));
    if (downCount > 0) result.push(`${downCount} node${downCount === 1 ? "" : "s"} down`);
    if (notSyncCount > 0) result.push(`${plural(notSyncCount, "segment")} not in sync`);
    if (standby && !standbyHealthy) result.push("standby coordinator not synchronized");
    if ((blockedSessions ?? 0) > 0) result.push(plural(blockedSessions ?? 0, "blocked session"));
    if ((blockingChains ?? 0) > 0) result.push(plural(blockingChains ?? 0, "blocking chain"));
    return result;
  }, [alertsSummary, downCount, notSyncCount, standby, standbyHealthy, blockedSessions, blockingChains]);

  const statusLabel = level === "healthy"
    ? "All systems operational"
    : level === "warning"
      ? "Degraded"
      : level === "critical"
        ? "Attention needed"
        : "Loading cluster status…";
  const statusDetail = level === "healthy"
    ? `${plural(segmentHostCount, "segment host")} healthy · ${plural(segmentCount, "segment")} in sync · no active alerts · no blocked sessions`
    : level === "unknown"
      ? "Waiting for cluster, alert and lock status snapshots."
      : issues.join(" · ");
  const tone = level === "healthy" ? colors.green : level === "warning" ? colors.yellow : level === "critical" ? colors.red : colors.textSecondary;

  const facts = [
    { to: "/queries", label: "Active queries", value: activeQueries },
    { to: "/sessions", label: "Active sessions", value: activeSessions },
    { to: "/locks", label: "Blocked sessions", value: blockedSessions },
    { to: "/locks", label: "Waiting locks", value: waitingLocks },
    { to: "/alerts", label: "Active alerts", value: activeAlerts },
  ];

  const initialLoading = [healthApi, trendsApi, sessionsApi, locksApi, alertsApi, rulesApi, queuesApi, xidAgeApi]
    .some((api) => api.loading && !api.data);
  const error = healthApi.error ?? trendsApi.error ?? sessionsApi.error ?? locksApi.error ?? alertsApi.error ?? rulesApi.error ?? queuesApi.error ?? xidAgeApi.error;

  return (
    <div>
      <Title level={3} style={{ marginBottom: 12 }}>Dashboard</Title>

      <ErrorAlert error={error} />

      <section className="dashboard-statusbar" aria-label="Cluster status summary">
        <div className="dashboard-status-main">
          <span className="dashboard-status-dot" style={{ background: tone }} />
          <div>
            <div className="dashboard-status-title" style={{ color: level === "critical" ? colors.red : undefined }}>{statusLabel}</div>
            <div className="dashboard-status-detail">{statusDetail}</div>
          </div>
        </div>
        <div className="dashboard-status-facts">
          {facts.map((fact) => (
            <Link key={fact.label} to={fact.to} className="dashboard-status-fact">
              <span className="dashboard-status-fact-value">{valueText(fact.value)}</span>
              <span className="dashboard-status-fact-label">{fact.label}</span>
            </Link>
          ))}
        </div>
      </section>

      <DashboardFlow
        segments={segments}
        frames={frames}
        sessionStats={sessionStats}
        locks={locks}
        queueWaiters={queueWaiters}
        loading={initialLoading}
        error={null}
        onRefresh={refreshAll}
      />

      <DashboardGuardrails alerts={alertsApi.data} rules={rulesApi.data} queues={queuesApi.data} xidAge={xidAgeApi.data} />

    </div>
  );
}
