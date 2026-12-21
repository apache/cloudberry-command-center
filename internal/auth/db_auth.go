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
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v4"

	"github.com/apache/cloudberry-command-center/internal/config"
)

var ErrInvalidCredentials = errors.New("invalid username or password")

// AuthenticateDatabase authenticates a UI login by opening a short-lived
// connection as the supplied Cloudberry role. The connection uses the normal
// Cloudberry pg_hba/password policy; the Command Center service account is not
// used to bypass password verification.
func AuthenticateDatabase(ctx context.Context, pg config.PGConfig, authConfig config.AuthConfig, username, password string) (*Identity, error) {
	username = strings.TrimSpace(username)
	if username == "" || password == "" || len(pg.Addrs) == 0 {
		return nil, ErrInvalidCredentials
	}
	dsn := config.ConnString(pg.Addrs[0], pg.DB, pg.User, pg.Password, pg.SSLMode, pg.SSLRootCert, pg.StatementTimeout)
	connConfig, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse database auth config: %w", err)
	}
	connConfig.User = username
	connConfig.Password = password

	conn, err := pgx.ConnectConfig(ctx, connConfig)
	if err != nil {
		return nil, ErrInvalidCredentials
	}
	defer func() { _ = conn.Close(context.Background()) }()

	var isSuper bool
	if err := conn.QueryRow(ctx, `SELECT rolsuper FROM pg_roles WHERE rolname = current_user`).Scan(&isSuper); err != nil {
		return nil, fmt.Errorf("read database role: %w", err)
	}

	role := RoleBasic
	if isSuper || databaseRoleMember(ctx, conn, authConfig.AdminRoles) {
		role = RoleAdmin
	} else if databaseRoleMember(ctx, conn, authConfig.OperatorRoles) {
		role = RoleOperator
	}
	return &Identity{Username: username, Role: role}, nil
}

func databaseRoleMember(ctx context.Context, conn *pgx.Conn, roleNames []string) bool {
	if len(roleNames) == 0 {
		return false
	}
	var member bool
	err := conn.QueryRow(ctx, `
SELECT EXISTS (
  SELECT 1
  FROM pg_roles r
  WHERE r.rolname = ANY($1::text[])
    AND (r.rolname = current_user OR pg_has_role(current_user, r.oid, 'member'))
)`, roleNames).Scan(&member)
	return err == nil && member
}
