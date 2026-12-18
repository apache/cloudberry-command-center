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

import React from "react";
import ReactDOM from "react-dom/client";
import { BrowserRouter } from "react-router-dom";
import { ConfigProvider, theme } from "antd";
import App from "./App";
import { ThemeProvider, useTheme } from "./contexts/ThemeContext";
import { TimeRangeProvider } from "./contexts/TimeRangeContext";
import { LiveUpdatesProvider } from "./contexts/LiveUpdatesContext";
import { getColors, FONT_MONO } from "./theme";
import "./index.css";

function ThemedApp() {
  const { mode } = useTheme();
  const c = getColors(mode);
  const isDark = mode === "dark";

  return (
    <ConfigProvider
      theme={{
        algorithm: isDark ? theme.darkAlgorithm : theme.defaultAlgorithm,
        token: {
          colorPrimary: c.primary,
          colorBgContainer: c.bgCard,
          colorBgLayout: c.bgMain,
          colorBgElevated: c.bgElevated,
          colorBorder: c.border,
          colorBorderSecondary: c.border,
          colorText: c.textPrimary,
          colorTextSecondary: c.textSecondary,
          colorTextTertiary: c.textSecondary,
          colorTextQuaternary: c.textSecondary,
          borderRadius: 4,
          fontFamily: FONT_MONO,
          fontSize: 13,
          colorBgSpotlight: c.bgHover,
          colorLink: c.primary,
          colorLinkHover: c.cyan,
          colorSuccess: c.green,
          colorWarning: c.yellow,
          colorError: c.red,
          colorInfo: c.primary,
        },
        components: {
          Layout: {
            siderBg: c.bgSidebar,
            bodyBg: c.bgMain,
            headerBg: c.bgSidebar,
            footerBg: "transparent",
          },
          Menu: isDark
            ? {
                darkItemBg: "transparent",
                darkItemSelectedBg: c.bgSelected,
                darkItemHoverBg: c.bgSidebarHover,
                darkItemColor: c.textSecondary,
                darkItemSelectedColor: c.cyan,
              }
            : {
                itemBg: "transparent",
                itemSelectedBg: c.bgSelected,
                itemHoverBg: c.bgSidebarHover,
                itemColor: c.textSecondary,
                itemSelectedColor: c.primary,
              },
          Card: {
            colorBgContainer: c.bgCard,
            colorBorderSecondary: c.border,
          },
          Table: {
            colorBgContainer: c.bgCard,
            headerBg: isDark ? c.bgSidebar : c.bgCode,
            headerColor: c.textHeading,
            rowHoverBg: c.bgHover,
            borderColor: c.border,
            headerBorderRadius: 4,
          },
          Descriptions: {
            colorBgContainer: c.bgCard,
            labelBg: isDark ? c.bgSidebar : c.bgCode,
            colorSplit: c.border,
          },
          Modal: {
            contentBg: c.bgCard,
            headerBg: c.bgCard,
            footerBg: c.bgCard,
          },
          Input: {
            colorBgContainer: isDark ? c.bgCode : "#ffffff",
            colorBorder: c.border,
            activeBorderColor: c.primary,
            hoverBorderColor: c.borderActive,
          },
          Select: {
            colorBgContainer: isDark ? c.bgCode : "#ffffff",
            colorBorder: c.border,
            optionSelectedBg: c.bgSelected,
          },
          InputNumber: {
            colorBgContainer: isDark ? c.bgCode : "#ffffff",
            colorBorder: c.border,
          },
          Switch: {
            colorPrimary: c.primary,
          },
          Collapse: {
            colorBgContainer: c.bgCard,
            colorBorder: c.border,
            headerBg: isDark ? c.bgSidebar : c.bgCode,
          },
          Statistic: {
            colorTextDescription: c.textSecondary,
          },
          Tag: {
            colorBgContainer: isDark ? c.bgCode : c.bgCode,
            colorBorder: c.border,
          },
          Spin: {
            colorPrimary: c.cyan,
          },
          Alert: {
            colorInfoBg: c.bgCode,
            colorInfoBorder: c.border,
            colorWarningBg: c.alertWarningBg,
            colorWarningBorder: c.alertWarningBorder,
          },
          Pagination: {
            colorBgContainer: c.bgCard,
          },
        },
      }}
    >
      <BrowserRouter>
        <TimeRangeProvider>
          <LiveUpdatesProvider>
            <App />
          </LiveUpdatesProvider>
        </TimeRangeProvider>
      </BrowserRouter>
    </ConfigProvider>
  );
}

ReactDOM.createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    <ThemeProvider>
      <ThemedApp />
    </ThemeProvider>
  </React.StrictMode>,
);
