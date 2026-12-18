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

/**
 * Apache Cloudberry Command Center theme.
 *
 * A compact, neutral data-workspace palette with Cloudberry's Berry Orange
 * accent. UI text uses a system sans-serif; SQL, identifiers and plans keep
 * the monospace face.
 */

export type ThemeMode = "dark" | "light";

/* ------------------------------------------------------------------ */
/*  Color palettes                                                     */
/* ------------------------------------------------------------------ */

export interface ThemeColors {
  /* Backgrounds */
  bgMain: string;
  bgSidebar: string;
  bgCard: string;
  bgCode: string;
  bgHover: string;
  bgSelected: string;
  bgSidebarHover: string;
  bgElevated: string;

  /* Text */
  textPrimary: string;
  textSecondary: string;
  textHeading: string;

  /* Accents */
  primary: string;
  primaryHover: string;
  primarySoft: string;
  brandOrange: string;
  brandYellow: string;
  green: string;
  yellow: string;
  red: string;
  orange: string;
  mirror: string;
  tooltipBg: string;

  /* Borders */
  border: string;
  borderActive: string;

  /* Code block text */
  codeText: string;

  /* Modal overlay */
  modalOverlay: string;

  /* Alert warning */
  alertWarningBg: string;
  alertWarningBorder: string;
}

const DARK: ThemeColors = {
  bgMain: "#0e131b",
  bgSidebar: "#111721",
  bgCard: "#161d28",
  bgCode: "#101721",
  bgHover: "#1d2634",
  bgSelected: "#3a2115",
  bgSidebarHover: "#192231",
  bgElevated: "#1b2431",

  textPrimary: "#d5dde8",
  textSecondary: "#8d9bad",
  textHeading: "#f1f4f8",

  primary: "#d34f0a",
  primaryHover: "#f47b2e",
  primarySoft: "#2c1b12",
  brandOrange: "#ff5900",
  brandYellow: "#fea315",
  green: "#5dc58d",
  yellow: "#e0b45a",
  red: "#f07a7a",
  orange: "#f4a26b",
  mirror: "#b8a4ff",
  tooltipBg: "#2c384a",

  border: "#263141",
  borderActive: "#3a4a5f",

  codeText: "#f1ab80",
  modalOverlay: "rgba(0, 0, 0, 0.7)",
  alertWarningBg: "#2b2418",
  alertWarningBorder: "#59461f",
};

const LIGHT: ThemeColors = {
  bgMain: "#f7f8fa",
  bgSidebar: "#ffffff",
  bgCard: "#ffffff",
  bgCode: "#f6f7f9",
  bgHover: "#f2f4f7",
  bgSelected: "#fff1e7",
  bgSidebarHover: "#f4f5f7",
  bgElevated: "#ffffff",

  textPrimary: "#344054",
  textSecondary: "#667085",
  textHeading: "#101828",

  primary: "#c2410c",
  primaryHover: "#9a3412",
  primarySoft: "#fff4ec",
  brandOrange: "#ff5900",
  brandYellow: "#fea315",
  green: "#2f7d4f",
  yellow: "#b7791f",
  red: "#c0392b",
  orange: "#c2410c",
  mirror: "#6b5ca5",
  tooltipBg: "#101828",

  border: "#e4e7ec",
  borderActive: "#cbd5e1",

  codeText: "#b54708",
  modalOverlay: "rgba(16, 24, 40, 0.45)",
  alertWarningBg: "#fffaeb",
  alertWarningBorder: "#fedf89",
};

export function getColors(mode: ThemeMode): ThemeColors {
  return mode === "dark" ? DARK : LIGHT;
}

/* ------------------------------------------------------------------ */
/*  Shared constants                                                   */
/* ------------------------------------------------------------------ */

export const SIDEBAR_WIDTH = 208;
export const SIDEBAR_COLLAPSED_WIDTH = 52;
export const FONT_UI =
  "-apple-system, BlinkMacSystemFont, 'Segoe UI', 'Inter', Roboto, 'Helvetica Neue', Arial, sans-serif";
export const FONT_MONO =
  "'IBM Plex Mono', 'Fira Code', 'Fira Mono', 'Cascadia Code', 'Consolas', 'SF Mono', monospace";

/* ------------------------------------------------------------------ */
/*  Reusable inline-style objects                                      */
/* ------------------------------------------------------------------ */

/** Style for <pre> code blocks (query text, plan text, etc.) */
export function getCodeBlockStyle(mode: ThemeMode): React.CSSProperties {
  const c = getColors(mode);
  return {
    background: c.bgCode,
    color: c.codeText,
    padding: 12,
    borderRadius: 6,
    border: `1px solid ${c.border}`,
    overflow: "auto",
    maxHeight: 400,
    fontSize: 13,
    fontFamily: FONT_MONO,
    lineHeight: 1.6,
  };
}

/* Keep a static dark export for backward compat (TV is the dark palette) */
export const TV = { ...DARK, sidebarWidth: SIDEBAR_WIDTH, sidebarCollapsedWidth: SIDEBAR_COLLAPSED_WIDTH, fontMono: FONT_MONO };

/* ------------------------------------------------------------------ */
/*  State / status color maps (accent colors are the same in both)     */
/* ------------------------------------------------------------------ */

export function getSessionStateColors(mode: ThemeMode): Record<string, string> {
  const c = getColors(mode);
  return {
    active: c.green,
    idle: c.textSecondary,
    "idle in transaction": c.orange,
    "idle in transaction (aborted)": c.red,
    fastpath: c.primary,
    disabled: c.textSecondary,
    blocked: c.red,
  };
}

export function getQueryStatusColors(mode: ThemeMode): Record<string, string> {
  const c = getColors(mode);
  return {
    start: c.primary,
    done: c.green,
    error: c.red,
    canceled: c.yellow,
    idle: c.textSecondary,
  };
}

/** Dashboard icon colors keyed by normalised session state. */
export function getDashboardStateIcons(mode: ThemeMode): Record<string, string> {
  const c = getColors(mode);
  return {
    active: c.green,
    idle: c.textSecondary,
    "idle in transaction": c.yellow,
    blocked: c.red,
  };
}

/* Legacy static exports (dark mode) for files that don't use context yet */
export const sessionStateColors = getSessionStateColors("dark");
export const queryStatusColors = getQueryStatusColors("dark");
export const dashboardStateIcons = getDashboardStateIcons("dark");
export const codeBlockStyle = getCodeBlockStyle("dark");
