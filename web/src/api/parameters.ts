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

import { get, post, type RequestOptions } from "./http";
import type { Operation, OperationPreview, OperationStart, OperationState } from "./operations";

/** The values in postgresql.conf. null means "not set". */
export interface ParameterValues {
  coordinator: string | null;
  segments: string | null;
}

export interface Parameter {
  name: string;
  type: "bool" | "enum" | "integer" | "real" | "string";
  unit: string;
  min: string;
  max: string;
  enum: string[] | null;
  default: string;
  description: string;
}

/** A parameter on the coordinator (content -1) or on an acting primary. */
export interface ParameterInstance {
  content: number;
  host: string;
  file: string | null;
  running: string;
  /** The value in the file is used only after a restart. */
  pending: boolean;
}

export type ParameterEffect = "reload" | "new-sessions" | "restart";

export interface CurrentParameter {
  parameter: Parameter;
  effect: ParameterEffect;
  instances: ParameterInstance[];
  values: ParameterValues;
  /** The segments have different values; `values` has only one of them. */
  mixed: boolean;
}

export interface ParameterPreview extends CurrentParameter, OperationPreview {
  new: ParameterValues;
}

export interface ParameterChange {
  id: string;
  name: string;
  user: string;
  reason: string;
  state: OperationState;
  message: string;
  started: string;
  finished: string | null;
  old: ParameterValues;
  new: ParameterValues;
  mixed: boolean;
}

export interface WaitingParameter {
  name: string;
  default: string;
  instances: ParameterInstance[];
}

export interface ParameterChanges {
  enabled: boolean;
  editable: string[];
  waiting: WaitingParameter[];
  waitingError: string;
  restartCommand: string;
  changes: ParameterChange[];
}

export function getParameterChanges(options: RequestOptions = {}) {
  return get<ParameterChanges>("/api/configuration/changes", options);
}

export function getParameter(name: string, options: RequestOptions = {}) {
  return get<CurrentParameter>(`/api/configuration/parameter?name=${encodeURIComponent(name)}`, options);
}

export function previewParameter(name: string, values: ParameterValues, options: RequestOptions = {}) {
  return post<ParameterPreview>("/api/configuration/preview", { name, ...values }, options);
}

export function changeParameter(name: string, values: ParameterValues, start: OperationStart) {
  return post<Operation>("/api/configuration/change", { name, ...values, ...start });
}
