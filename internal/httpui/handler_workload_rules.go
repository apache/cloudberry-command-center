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

import (
	"net/http"

	"github.com/apache/cloudberry-command-center/internal/workload"
)

func (s *Server) SetWorkloadRuleService(service *workload.RuleService) {
	s.workloadRules = service
}

func (s *Server) handleGetWorkloadRules(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.workloadRules == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "workload rules service is not initialized")
		return
	}
	writeJSON(w, http.StatusOK, s.workloadRules.StateView())
}
