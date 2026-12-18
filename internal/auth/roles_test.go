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

package auth

import "testing"

func TestEffectiveRole(t *testing.T) {
	tests := []struct {
		name     string
		super    bool
		admin    bool
		operator bool
		wantRole Role
		wantSrc  string
	}{
		{name: "superuser", super: true, wantRole: RoleAdmin, wantSrc: "superuser"},
		{name: "admin membership", admin: true, operator: true, wantRole: RoleAdmin, wantSrc: "admin_roles"},
		{name: "operator membership", operator: true, wantRole: RoleOperator, wantSrc: "operator_roles"},
		{name: "basic", wantRole: RoleBasic, wantSrc: "basic"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			role, source := effectiveRole(test.super, test.admin, test.operator)
			if role != test.wantRole || source != test.wantSrc {
				t.Fatalf("effectiveRole = %s/%s, want %s/%s", role, source, test.wantRole, test.wantSrc)
			}
		})
	}
}
