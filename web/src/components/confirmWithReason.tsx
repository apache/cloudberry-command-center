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

import type { ReactNode } from "react";
import { Input, Modal } from "antd";

interface ConfirmWithReasonOptions {
  title: string;
  content: ReactNode;
  okText: string;
  cancelText?: string;
  /** Gets the trimmed reason, or undefined when the field was left empty. */
  onOk: (reason?: string) => Promise<void>;
}

/** Confirm a cancel or terminate action and ask for an optional reason. */
export function confirmWithReason({ title, content, okText, cancelText, onOk }: ConfirmWithReasonOptions) {
  let reason = "";
  Modal.confirm({
    title,
    content: (
      <div>
        <div style={{ marginBottom: 12 }}>{content}</div>
        <Input
          aria-label="Reason"
          placeholder="Reason (optional), shown to the client"
          maxLength={120}
          onChange={(event) => {
            reason = event.target.value;
          }}
        />
      </div>
    ),
    okText,
    cancelText,
    okType: "danger",
    onOk: () => onOk(reason.trim() || undefined),
  });
}
