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

import { useEffect, useRef } from "react";
import { useLiveUpdates } from "../contexts/LiveUpdatesContext";

// Refresh a page's data only when a new SSE snapshot arrives after mount.
export function useLiveRefresh(refresh: () => void): void {
  const { revision } = useLiveUpdates();
  const refreshRef = useRef(refresh);
  const lastRevision = useRef(revision);
  refreshRef.current = refresh;

  useEffect(() => {
    if (revision === lastRevision.current) return;
    lastRevision.current = revision;
    refreshRef.current();
  }, [revision]);
}
