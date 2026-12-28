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

import type { ParameterEffect, ParameterInstance, ParameterValues, Parameter } from "./api/client";

/** What the preview of a change starts with. Without values, it starts with the current ones. */
export interface ParameterEdit {
  name: string;
  values?: ParameterValues;
}

export const EFFECTS: Record<ParameterEffect, { label: string; color: string }> = {
  reload: { label: "Used after a reload", color: "green" },
  "new-sessions": { label: "Only new sessions use it", color: "blue" },
  restart: { label: "Needs a restart", color: "orange" },
};

export function showValue(value: string | null): string {
  if (value === null) return "not set";
  return value === "" ? "''" : value;
}

export function showValues({ coordinator, segments }: ParameterValues): string {
  if (coordinator === segments) return showValue(segments);
  return `coordinator ${showValue(coordinator)}, segments ${showValue(segments)}`;
}

/** What the server accepts, for the line below the input. */
export function describeRange(parameter: Parameter): string {
  const parts: string[] = [];
  if (parameter.type === "integer" || parameter.type === "real") {
    parts.push(`${parameter.min} to ${parameter.max}${parameter.unit ? `, in units of ${parameter.unit} if you enter none` : ""}`);
  }
  parts.push(`default ${showValue(parameter.default)}`);
  return parts.join("; ");
}

/** The link to the preview of a change. Nothing is applied by it. */
export function editLink({ name, values }: ParameterEdit): string {
  const query = new URLSearchParams({ change: name });
  if (values?.coordinator != null) query.set("coordinator", values.coordinator);
  if (values?.segments != null) query.set("segments", values.segments);
  return `/configuration?${query}`;
}

export function editFromLink(query: URLSearchParams): ParameterEdit | null {
  const name = query.get("change");
  if (!name) return null;
  const values = { coordinator: query.get("coordinator"), segments: query.get("segments") };
  return values.coordinator === null && values.segments === null ? { name } : { name, values };
}

/** Puts the segments with the same values into one row. */
export function groupInstances(instances: ParameterInstance[]): (ParameterInstance & { key: string; label: string })[] {
  const groups = new Map<string, ParameterInstance[]>();
  for (const instance of instances) {
    const key = JSON.stringify([instance.content === -1, instance.file, instance.running, instance.pending]);
    groups.set(key, [...(groups.get(key) ?? []), instance]);
  }
  return [...groups].map(([key, members]) => {
    const first = members[0]!;
    const contents = members.map((member) => member.content);
    const label = first.content === -1 ? "Coordinator"
      : contents.length > 8 ? `${contents.length} segments (${contents.slice(0, 8).join(", ")}, …)`
        : `${contents.length === 1 ? "Segment" : "Segments"} ${contents.join(", ")}`;
    return { ...first, key, label };
  });
}
