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


import type { AuthRole } from "../api/auth";
import { useAuth } from "../contexts/AuthContext";

/** What a role may do. Mirrors the backend role checks. */
export type Capability = "operate" | "admin";

const ROLE_RANK: Record<AuthRole, number> = { basic: 0, operator: 1, admin: 2 };
const REQUIRED_RANK: Record<Capability, number> = { operate: 1, admin: 2 };

/** True when `role` grants `capability`. With auth disabled everything is allowed. */
export function roleCan(
  role: AuthRole | null | undefined,
  capability: Capability,
  authEnabled = true,
): boolean {
  if (!authEnabled) return true;
  if (!role) return false;
  return (ROLE_RANK[role] ?? -1) >= REQUIRED_RANK[capability];
}

/**
 * True when the signed-in user may perform `capability`:
 * "operate" (cancel/terminate, acknowledge, other actions) needs operator or
 * admin; "admin" (settings, audit log, users & roles) needs admin.
 */
export function useCan(capability: Capability): boolean {
  const { enabled, user } = useAuth();
  return roleCan(user?.role, capability, enabled);
}
