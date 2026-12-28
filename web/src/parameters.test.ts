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

import { describe, expect, it } from "vitest";
import { describeRange, editFromLink, editLink, groupInstances, showValues } from "./parameters";

describe("links to a change", () => {
  it("keeps quotes, spaces and signs", () => {
    const edit = { name: "temp_tablespaces", values: { coordinator: `"my space" & 'x'=+1`, segments: "a,b" } };
    expect(editFromLink(new URLSearchParams(editLink(edit).split("?")[1]))).toEqual(edit);
  });
  it("tells no value from an empty one", () => {
    expect(editFromLink(new URLSearchParams("change=work_mem"))).toEqual({ name: "work_mem" });
    expect(editFromLink(new URLSearchParams("change=work_mem&segments="))).toEqual({
      name: "work_mem", values: { coordinator: null, segments: "" },
    });
    expect(editFromLink(new URLSearchParams(""))).toBeNull();
  });
});

describe("showValues", () => {
  it("names both sides only when they differ", () => {
    expect(showValues({ coordinator: null, segments: null })).toBe("not set");
    expect(showValues({ coordinator: "64MB", segments: "64MB" })).toBe("64MB");
    expect(showValues({ coordinator: "60", segments: null })).toBe("coordinator 60, segments not set");
    expect(showValues({ coordinator: "", segments: "" })).toBe("''");
  });
});

describe("groupInstances", () => {
  const instance = { host: "sdw", file: "64MB", running: "64MB", pending: false };
  it("shows a segment that differs in its own row", () => {
    const rows = groupInstances([
      { ...instance, content: -1 }, { ...instance, content: 0 }, { ...instance, content: 1, file: null }, { ...instance, content: 2 },
    ]);
    expect(rows.map((row) => row.label)).toEqual(["Coordinator", "Segments 0, 2", "Segment 1"]);
  });
  it("keeps the label short", () => {
    const rows = groupInstances(Array.from({ length: 200 }, (_, content) => ({ ...instance, content })));
    expect(rows).toHaveLength(1);
    expect(rows[0]!.label).toBe("200 segments (0, 1, 2, 3, 4, 5, 6, 7, …)");
  });
});

describe("describeRange", () => {
  const parameter = { name: "p", type: "integer" as const, unit: "kB", min: "64", max: "100", enum: null, default: "32MB", description: "" };
  it("says the unit and the default", () => {
    expect(describeRange(parameter)).toBe("64 to 100, in units of kB if you enter none; default 32MB");
    expect(describeRange({ ...parameter, type: "bool", unit: "", default: "on" })).toBe("default on");
  });
});
