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

import { describe, expect, it, vi } from "vitest";
import { ApiError } from "./api/http";
import { reportCancelError } from "./cancelQuery";

describe("reportCancelError", () => {
  it("shows the server message and reloads once on a conflict", () => {
    const refresh = vi.fn();
    const notify = { warning: vi.fn(), error: vi.fn() };
    reportCancelError(new ApiError(409, "query 1/2 has already ended or changed"), refresh, notify);
    expect(notify.warning).toHaveBeenCalledWith("query 1/2 has already ended or changed");
    expect(notify.error).not.toHaveBeenCalled();
    expect(refresh).toHaveBeenCalledTimes(1);
  });

  it("does not reload on other errors", () => {
    const refresh = vi.fn();
    const notify = { warning: vi.fn(), error: vi.fn() };
    reportCancelError(new ApiError(500, "boom"), refresh, notify);
    expect(notify.error).toHaveBeenCalledWith("Failed: boom");
    expect(refresh).not.toHaveBeenCalled();
  });
});
