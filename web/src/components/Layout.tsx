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

import { useState, type CSSProperties } from "react";
import { Outlet, useNavigate, useLocation } from "react-router-dom";
import { Layout as AntLayout, Menu, Button, Space, Tooltip } from "antd";
import {
  MenuFoldOutlined,
  MenuUnfoldOutlined,
  SunOutlined,
  MoonOutlined,
} from "@ant-design/icons";
import { useTheme } from "../contexts/ThemeContext";
import { getColors, SIDEBAR_WIDTH, SIDEBAR_COLLAPSED_WIDTH, FONT_MONO } from "../theme";
import { navigationConfig, getAllNavigationItems, getActiveNavItem } from "../navigation";
import TimeRangeSelector from "./TimeRangeSelector";
import LiveUpdatesControl from "./LiveUpdatesControl";
import UserMenu from "./UserMenu";
import { useAuth } from "../contexts/AuthContext";

const { Sider, Content, Footer } = AntLayout;

export default function Layout() {
  const navigate = useNavigate();
  const location = useLocation();
  const [collapsed, setCollapsed] = useState(false);
  const { mode, toggle } = useTheme();
  const { enabled: authEnabled, user } = useAuth();
  const c = getColors(mode);

  // Get active navigation item based on current path
  const activeNavItem = getActiveNavItem(location.pathname);
  const selectedKey = activeNavItem?.key ?? "dashboard";

  const plannedBadgeStyle: CSSProperties = {
    flexShrink: 0,
    padding: "0 4px",
    border: `1px solid ${c.borderActive}`,
    borderRadius: 3,
    color: c.textSecondary,
    fontSize: 9,
    lineHeight: "14px",
    letterSpacing: 0.3,
    textTransform: "uppercase",
  };

  // Build menu items from navigation config
  const menuItems = navigationConfig.groups
    .filter((group) => group.key !== "admin" || !authEnabled || user?.role === "admin")
    .map((group) => ({
    type: "group" as const,
    label: group.label,
    children: group.items.map((item) => {
      const label = item.planned ? (
        <span
          style={{
            display: "inline-flex",
            alignItems: "center",
            gap: 4,
            maxWidth: "100%",
          }}
        >
          <span
            style={{
              overflow: "hidden",
              textOverflow: "ellipsis",
              whiteSpace: "nowrap",
              fontSize: 13,
            }}
          >
            {item.label}
          </span>
          <span
            style={plannedBadgeStyle}
            title="Planned - not implemented yet"
          >
            Soon
          </span>
        </span>
      ) : (
        item.label
      );

      return {
        key: item.key,
        icon: item.icon,
        label,
        // Planned pages have no route yet. Keep the entry visible but make
        // it non-clickable instead of navigating to a blank page.
        disabled: item.planned === true,
        title: item.planned
          ? `${item.label} - planned, not implemented yet`
          : undefined,
        path: item.path,
      };
    }),
  }));

  return (
    <AntLayout style={{ minHeight: "100vh" }}>
      <Sider
        width={SIDEBAR_WIDTH}
        collapsedWidth={SIDEBAR_COLLAPSED_WIDTH}
        collapsible
        collapsed={collapsed}
        onCollapse={setCollapsed}
        trigger={null}
        style={{
          background: c.bgSidebar,
          borderRight: `1px solid ${c.border}`,
          overflow: "hidden",
          height: "100vh",
          position: "fixed",
          left: 0,
          top: 0,
          bottom: 0,
          zIndex: 10,
        }}
      >
        <div
          style={{
            display: "flex",
            flexDirection: "column",
            height: "100vh",
          }}
        >
          {/* Logo / Title */}
          <div
            style={{
              flexShrink: 0,
              padding: collapsed ? "20px 0" : "20px 16px",
              textAlign: collapsed ? "center" : "left",
              borderBottom: `1px solid ${c.border}`,
              marginBottom: 8,
              cursor: "pointer",
            }}
            onClick={() => navigate("/")}
          >
            <span
              style={{
                color: c.cyan,
                fontSize: collapsed ? 20 : 16,
                fontWeight: 700,
                fontFamily: FONT_MONO,
                whiteSpace: "nowrap",
                letterSpacing: collapsed ? 0 : 1,
              }}
            >
              {collapsed ? "🐘" : (
                <>
                  <span style={{ display: "block" }}>Apache Cloudberry</span>
                  <span style={{ display: "block", fontSize: 12, letterSpacing: 0 }}>Command Center</span>
                </>
              )}
            </span>
          </div>

          {/* Navigation menu: scrolls independently above the bottom controls */}
          <div
            style={{
              flex: 1,
              minHeight: 0,
              overflowY: "auto",
              overflowX: "hidden",
            }}
          >
            <Menu
              theme={mode === "dark" ? "dark" : "light"}
              mode="inline"
              selectedKeys={[selectedKey]}
              items={menuItems}
              onClick={({ key }) => {
                const item = getAllNavigationItems().find((it) => it.key === key);
                if (item && !item.planned) {
                  navigate(item.path);
                }
              }}
              style={{
                background: "transparent",
                borderRight: "none",
                fontFamily: FONT_MONO,
              }}
            />
          </div>

          {/* Bottom controls: theme toggle + collapse toggle */}
          <div
            style={{
              flexShrink: 0,
              width: "100%",
              borderTop: `1px solid ${c.border}`,
              padding: "8px 0",
              textAlign: "center",
              display: "flex",
              flexDirection: collapsed ? "column" : "row",
              justifyContent: "center",
              gap: 4,
            }}
          >
            <Tooltip title={mode === "dark" ? "Switch to light theme" : "Switch to dark theme"}>
              <Button
                type="text"
                icon={mode === "dark" ? <SunOutlined /> : <MoonOutlined />}
                onClick={toggle}
                style={{
                  color: c.textSecondary,
                  fontSize: 16,
                  flex: collapsed ? undefined : 1,
                }}
              />
            </Tooltip>
            <Button
              type="text"
              icon={collapsed ? <MenuUnfoldOutlined /> : <MenuFoldOutlined />}
              onClick={() => setCollapsed(!collapsed)}
              style={{
                color: c.textSecondary,
                fontSize: 16,
                flex: collapsed ? undefined : 1,
              }}
            />
          </div>
        </div>
      </Sider>

      {/* Main content area */}
      <AntLayout
        style={{
          marginLeft: collapsed ? SIDEBAR_COLLAPSED_WIDTH : SIDEBAR_WIDTH,
          transition: "margin-left 0.2s",
          background: c.bgMain,
        }}
      >
        <Content
          style={{
            minHeight: "calc(100vh - 48px)",
            background: c.bgMain,
          }}
        >
          {navigationConfig.topBarItems?.timeRange && (
            <div
              style={{
                display: "flex",
                alignItems: "center",
                justifyContent: "flex-end",
                padding: "10px 24px",
                borderBottom: `1px solid ${c.border}`,
                background: c.bgMain,
                position: "sticky",
                top: 0,
                zIndex: 8,
              }}
            >
              <Space size={16} wrap>
                <LiveUpdatesControl />
                <TimeRangeSelector />
                <UserMenu />
              </Space>
            </div>
          )}
          <div style={{ padding: 24 }}>
            <Outlet />
          </div>
        </Content>
        <Footer
          style={{
            textAlign: "center",
            color: c.textSecondary,
            background: "transparent",
            padding: "12px 24px",
            fontFamily: FONT_MONO,
            fontSize: 12,
            borderTop: `1px solid ${c.border}`,
          }}
        >
          Apache Cloudberry Command Center
        </Footer>
      </AntLayout>
    </AntLayout>
  );
}
