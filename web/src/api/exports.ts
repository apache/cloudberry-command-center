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

import { fetchOk } from "./http";

export type ExportFormat = "csv" | "json";

export interface ExportFile {
  blob: Blob;
  filename: string;
  /** More rows matched than the file contains. */
  truncated: boolean;
}

/**
 * Fetch an export. Rejects when the server aborts the download, so a partial
 * file is never saved.
 */
export async function fetchExport(url: string): Promise<ExportFile> {
  const resp = await fetchOk(url);
  const body = await resp.blob();
  const isCsv = (resp.headers.get("Content-Type") ?? "").startsWith("text/csv");
  const filename = /filename="([^"]+)"/.exec(resp.headers.get("Content-Disposition") ?? "")?.[1];
  return {
    // Excel reads a CSV file as UTF-8 only when it starts with a byte order mark.
    blob: isCsv ? new Blob(["\ufeff", body], { type: body.type }) : body,
    filename: filename ?? (isCsv ? "export.csv" : "export.json"),
    truncated: resp.headers.get("X-Truncated") === "true",
  };
}
