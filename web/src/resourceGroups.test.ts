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
import type { ResourceGroupChangeResult, ResourceGroupInfo, ResourceGroupsResponse } from "./api/client";
import { applicationOptions, currentRunAs, describeOutcome, highestHost, ioLimitText, isSet, limitText, queuedQueries, runAsRoles, waitingGroups } from "./resourceGroups";

const group = (hosts: ResourceGroupInfo["hosts"]) => ({ hosts }) as ResourceGroupInfo;

describe("highestHost", () => {
  it("ignores hosts without a value and never reports 0 for them", () => {
    expect(highestHost(group([]), "cpuPercent")).toBeNull();
    expect(highestHost(group([{ hostname: "a", cpuPercent: null, memoryMb: 5 }]), "cpuPercent")).toBeNull();
    expect(highestHost(group([
      { hostname: "a", cpuPercent: 3, memoryMb: null },
      { hostname: "b", cpuPercent: 41.5, memoryMb: null },
    ]), "cpuPercent")).toBe(41.5);
  });
});

describe("waitingGroups", () => {
  it("leaves out groups without a queue or without a measurement", () => {
    const queue = (name: string, queueing: number | null) => ({ name, queueing }) as ResourceGroupInfo;
    const names = waitingGroups([queue("a", 1), queue("b", null), queue("c", 0), queue("d", 7)]).map((item) => item.name);
    expect(names).toEqual(["d", "a"]);
  });

  it("does not report 0 queued queries when the usage is unknown", () => {
    const response = (usageAt: string | null, ...queued: (number | null)[]) =>
      ({ usageAt, groups: queued.map((queueing) => ({ queueing })) }) as ResourceGroupsResponse;
    expect(queuedQueries(response(null))).toBeNull();
    expect(queuedQueries(response("2026-06-01T00:00:00Z", 0, null))).toBeNull();
    expect(queuedQueries(response("2026-06-01T00:00:00Z", 2, 1))).toBe(3);
  });
});

describe("limits", () => {
  it("shows only the disk limits that are set", () => {
    const limit = { tablespace: "*", readMBps: null, writeMBps: 50, readIOPS: 100, writeIOPS: null };
    expect(ioLimitText(limit)).toBe("all tablespaces: write 50 MB/s, read 100 IOPS");
  });

  it("names a missing limit", () => {
    expect(limitText(-1, "%")).toBe("no limit");
    expect(limitText(40, "%")).toBe("40%");
    expect(isSet("-1")).toBe(false);
    expect(isSet("0-3")).toBe(true);
  });
});

describe("describeOutcome", () => {
  const result = (outcome: ResourceGroupChangeResult["outcome"], ...statuses: ResourceGroupChangeResult["results"][number]["status"][]) =>
    describeOutcome({ outcome, group: null, results: statuses.map((status) => ({ sql: "x", status })) });

  it("does not call a partly applied change a success or a failure", () => {
    const partial = result("partial", "applied", "failed", "not_run");
    expect(partial.type).toBe("warning");
    expect(partial.text).toContain("Only 1 of 3");
    expect(result("applied", "applied").type).toBe("success");
    expect(result("failed", "failed", "not_run").text).toBe("Nothing was changed.");
    expect(result("unknown", "applied", "unknown").text).toContain("may or may not");
  });
});

describe("groups per database", () => {
  it("finds only the setting of this role in this database", () => {
    const settings = [{ role: "", database: "dw", runAs: "a", group: "" }, { role: "etl", database: "dw", runAs: "b", group: "" }];
    expect(currentRunAs(settings, "etl", "dw")).toBe("b");
    expect(currentRunAs(settings, "etl", "other")).toBe("");
    expect(currentRunAs(settings, undefined, "dw")).toBe("");
  });

  it("offers no superuser to run as", () => {
    const role = (name: string, superuser: boolean) => ({ name, superuser, canLogin: true });
    const groups = [{ name: "g", roles: [role("b", false), role("root", true), role("a", false)] }] as ResourceGroupInfo[];
    expect(runAsRoles(groups)).toEqual([{ name: "a", group: "g" }, { name: "b", group: "g" }]);
  });

  it("quotes names for SQL, the shell and a URL", () => {
    expect(applicationOptions("etl", "etl_batch")).toEqual({
      grant: 'GRANT "etl_batch" TO "etl";', pgoptions: "PGOPTIONS='-c role=etl_batch'", url: "options=-c%20role%3Detl_batch",
    });
    const odd = applicationOptions('a"b', "it's one");
    expect(odd.grant).toBe(`GRANT "it's one" TO "a""b";`);
    expect(odd.pgoptions).toBe(String.raw`PGOPTIONS='-c role=it'\''s\ one'`);
  });
});
