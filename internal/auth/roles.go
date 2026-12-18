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

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v4"

	"github.com/apache/cloudberry-command-center/internal/config"
)

type DatabaseRole struct {
	Name          string     `json:"name"`
	CanLogin      bool       `json:"canLogin"`
	Superuser     bool       `json:"superuser"`
	CreateDB      bool       `json:"createDb"`
	CreateRole    bool       `json:"createRole"`
	Inherit       bool       `json:"inherit"`
	ValidUntil    *time.Time `json:"validUntil,omitempty"`
	EffectiveRole Role       `json:"effectiveRole"`
	RoleSource    string     `json:"roleSource"`
	MemberOf      []string   `json:"memberOf"`
}

// ListDatabaseRoles returns non-system PostgreSQL roles and the UI permission
// that each role would receive after the configured admin/operator mapping.
func ListDatabaseRoles(ctx context.Context, pg config.PGConfig, authConfig config.AuthConfig) ([]DatabaseRole, error) {
	if len(pg.Addrs) == 0 {
		return nil, fmt.Errorf("list database roles: no coordinator address configured")
	}
	dsn := config.ConnString(pg.Addrs[0], pg.DB, pg.User, pg.Password, pg.SSLMode, pg.SSLRootCert, pg.StatementTimeout)
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("connect to coordinator database: %w", err)
	}
	defer func() { _ = conn.Close(context.Background()) }()

	rows, err := conn.Query(ctx, `
SELECT r.rolname, r.rolcanlogin, r.rolsuper, r.rolcreatedb, r.rolcreaterole, r.rolinherit, r.rolvaliduntil,
       (r.rolsuper OR EXISTS (
          SELECT 1 FROM pg_roles a
          WHERE a.rolname = ANY($1::text[])
            AND (a.rolname = r.rolname OR pg_has_role(r.oid, a.oid, 'member'))
       )) AS admin_member,
       EXISTS (
          SELECT 1 FROM pg_roles o
          WHERE o.rolname = ANY($2::text[])
            AND (o.rolname = r.rolname OR pg_has_role(r.oid, o.oid, 'member'))
       ) AS operator_member,
       COALESCE((
          SELECT array_agg(m.rolname::text ORDER BY m.rolname::text)
          FROM pg_auth_members am
          JOIN pg_roles m ON m.oid = am.roleid
          WHERE am.member = r.oid
       ), '{}'::text[]) AS member_of
FROM pg_roles r
WHERE r.rolname !~ '^pg_'
ORDER BY r.rolcanlogin DESC, r.rolname`, authConfig.AdminRoles, authConfig.OperatorRoles)
	if err != nil {
		return nil, fmt.Errorf("query database roles: %w", err)
	}
	defer rows.Close()

	roles := make([]DatabaseRole, 0)
	for rows.Next() {
		var role DatabaseRole
		var adminMember, operatorMember bool
		if err := rows.Scan(
			&role.Name, &role.CanLogin, &role.Superuser, &role.CreateDB, &role.CreateRole,
			&role.Inherit, &role.ValidUntil, &adminMember, &operatorMember, &role.MemberOf,
		); err != nil {
			return nil, fmt.Errorf("scan database role: %w", err)
		}
		role.EffectiveRole, role.RoleSource = effectiveRole(role.Superuser, adminMember, operatorMember)
		roles = append(roles, role)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read database roles: %w", err)
	}
	return roles, nil
}

func effectiveRole(superuser, adminMember, operatorMember bool) (Role, string) {
	if superuser {
		return RoleAdmin, "superuser"
	}
	if adminMember {
		return RoleAdmin, "admin_roles"
	}
	if operatorMember {
		return RoleOperator, "operator_roles"
	}
	return RoleBasic, "basic"
}
