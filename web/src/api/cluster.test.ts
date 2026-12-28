// Licensed to the Apache Software Foundation (ASF) under one or more
// contributor license agreements. See the NOTICE file distributed
// with this work for additional information regarding copyright
// ownership. The ASF licenses this file to You under the Apache
// License, Version 2.0 (the "License"); you may not use this file
// except in compliance with the License. You may obtain a copy of the
// License at
//
//    http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or
// implied. See the License for the specific language governing
// permissions and limitations under the License.

import { describe, expect, it } from "vitest";
import { isNotInSync, type SegmentInfo } from "./cluster";

const segment = (over: Partial<SegmentInfo>): SegmentInfo => ({
  dbid: 2, content: 0, role: "p", preferredRole: "p", mode: "n", status: "u", port: 6000,
  hostname: "sdw1", address: "sdw1", datadir: "/data/gpseg0", mirrored: true, ...over,
});

describe("isNotInSync", () => {
  it("needs a mirror", () => {
    expect(isNotInSync(segment({}))).toBe(true);
    expect(isNotInSync(segment({ mode: "s" }))).toBe(false);
    expect(isNotInSync(segment({ mirrored: false }))).toBe(false);
    expect(isNotInSync(segment({ content: -1 }))).toBe(false);
  });
});
