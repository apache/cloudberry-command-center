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


import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiError, encodePathSegment, get, isAbortError, post } from "./http";

function stubFetch(response: Response) {
  const fetchMock = vi.fn(async () => response);
  vi.stubGlobal("fetch", fetchMock);
  return fetchMock;
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("http helpers", () => {
  it("parses JSON bodies", async () => {
    stubFetch(new Response(JSON.stringify({ ok: true }), { status: 200 }));
    await expect(get<{ ok: boolean }>("/api/x")).resolves.toEqual({ ok: true });
  });

  it("returns undefined for 204 and empty bodies", async () => {
    stubFetch(new Response(null, { status: 204 }));
    await expect(post("/api/x", {})).resolves.toBeUndefined();
    stubFetch(new Response("", { status: 200 }));
    await expect(get("/api/x")).resolves.toBeUndefined();
  });

  it("raises ApiError with the server message", async () => {
    stubFetch(new Response(JSON.stringify({ error: "nope" }), { status: 403, statusText: "Forbidden" }));
    const err = await get("/api/x").catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect((err as ApiError).status).toBe(403);
    expect((err as ApiError).message).toBe("nope");
  });

  it("passes the abort signal to fetch", async () => {
    const fetchMock = stubFetch(new Response("{}", { status: 200 }));
    const controller = new AbortController();
    await get("/api/x", { signal: controller.signal });
    expect(fetchMock).toHaveBeenCalledWith("/api/x", { signal: controller.signal });
  });

  it("recognises abort errors", () => {
    expect(isAbortError(new DOMException("aborted", "AbortError"))).toBe(true);
    expect(isAbortError(new Error("boom"))).toBe(false);
  });

  it("encodes path segments", () => {
    expect(encodePathSegment("host/a b")).toBe("host%2Fa%20b");
    expect(encodePathSegment(42)).toBe("42");
  });
});
