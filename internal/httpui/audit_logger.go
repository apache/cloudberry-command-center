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

package httpui

import "github.com/apache/cloudberry-command-center/internal/audit"

// SetAuditLogger replaces the UI audit logger with one shared by the whole
// process, so actions of background services appear in the same Audit Log.
// Call it after ConfigureAuth, which otherwise creates a UI-only logger.
func (s *Server) SetAuditLogger(logger *audit.Logger) {
	if logger != nil {
		s.auditLog = logger
	}
}
