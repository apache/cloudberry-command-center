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

package config

import "time"

// AuthConfig controls the first authentication/authorization slice. Users log
// in with a Cloudberry database role; role membership maps to UI permissions.
type AuthConfig struct {
	Enabled       bool          `config:"enabled" yaml:"enabled" json:"enabled"`
	SessionSecret string        `config:"session_secret" yaml:"session_secret" json:"-"`
	SessionTTL    time.Duration `config:"session_ttl" yaml:"session_ttl" json:"sessionTtl"`
	CookieName    string        `config:"cookie_name" yaml:"cookie_name" json:"cookieName"`
	AdminRoles    []string      `config:"admin_roles" yaml:"admin_roles" json:"adminRoles"`
	OperatorRoles []string      `config:"operator_roles" yaml:"operator_roles" json:"operatorRoles"`
	AuditLogFile  string        `config:"audit_log_file" yaml:"audit_log_file" json:"-"`
	AuditLogLimit int           `config:"audit_log_limit" yaml:"audit_log_limit" json:"auditLogLimit"`
}

func DefaultAuthConfig() AuthConfig {
	return AuthConfig{
		Enabled:       true,
		SessionTTL:    12 * time.Hour,
		CookieName:    "cc_session",
		AdminRoles:    []string{"gpadmin"},
		OperatorRoles: nil,
		AuditLogLimit: 1000,
	}
}
