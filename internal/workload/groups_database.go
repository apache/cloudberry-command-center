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

package workload

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v4"
)

// The database takes the resource group of a transaction from the current role.
// So a role can use another group in one database by running there as another
// role, which the setting "role" of ALTER ROLE ... IN DATABASE does at login.

// DatabaseAssignment is a stored setting that makes sessions run as another role.
type DatabaseAssignment struct {
	// Role is the role that logs in, "" for all roles.
	Role string `json:"role"`
	// Database is "" for all databases.
	Database string `json:"database"`
	RunAs    string `json:"runAs"`
	// Group is the resource group of RunAs, "" when that role does not exist.
	Group string `json:"group"`
	// Problem says why the setting has no effect, "" when it has one.
	Problem string `json:"problem,omitempty"`
}

// roleMembership is a role that another role is a direct member of. Before
// PostgreSQL 16 every membership allows SET ROLE and inherits the rights.
type roleMembership struct {
	role         string
	set, inherit bool
}

// noRole is the value of the setting that keeps the login role.
const noRole = "none"

// roleObjects says whether a role owns objects in one database, and whether
// objects there give rights to the role itself.
type roleObjects struct {
	owned, granted bool
}

const (
	assignmentsQuery = `
SELECT COALESCE(r.rolname, '')::text, COALESCE(d.datname, '')::text, substr(c.setting, strpos(c.setting, '=') + 1)
FROM pg_catalog.pg_db_role_setting s
CROSS JOIN LATERAL unnest(s.setconfig) AS c(setting)
LEFT JOIN pg_catalog.pg_roles r ON r.oid = s.setrole
LEFT JOIN pg_catalog.pg_database d ON d.oid = s.setdatabase
WHERE c.setting LIKE 'role=%'
ORDER BY 1, 2`

	membersQuery = `
SELECT m.rolname::text, g.rolname::text,
       bool_or(COALESCE((to_jsonb(a) ->> 'set_option')::boolean, true)),
       bool_or(COALESCE((to_jsonb(a) ->> 'inherit_option')::boolean, true))
FROM pg_catalog.pg_auth_members a
JOIN pg_catalog.pg_roles m ON m.oid = a.member
JOIN pg_catalog.pg_roles g ON g.oid = a.roleid
GROUP BY 1, 2
ORDER BY 1, 2`

	// The database postgres is marked as a template, but people use it.
	databasesQuery = `
SELECT datname::text FROM pg_catalog.pg_database
WHERE datallowconn AND datname NOT IN ('template0', 'template1')
ORDER BY 1`

	roleObjectsQuery = `
SELECT COALESCE(bool_or(s.deptype = 'o'), false), COALESCE(bool_or(s.deptype IN ('a', 'r')), false)
FROM pg_catalog.pg_shdepend s
JOIN pg_catalog.pg_database d ON d.datname = $1
  AND (d.oid = s.dbid OR s.classid = 'pg_catalog.pg_database'::regclass AND s.objid = d.oid)
JOIN pg_catalog.pg_roles r ON r.oid = s.refobjid AND r.rolname = $2
WHERE s.refclassid = 'pg_catalog.pg_authid'::regclass`
)

// readAssignments adds the settings, the role memberships and the databases.
// The groups and their roles must have been read.
func (d *pgGroupDB) readAssignments(ctx context.Context, state *GroupState) error {
	state.Assignments, state.Databases = make([]DatabaseAssignment, 0), make([]string, 0)
	state.memberOf = make(map[string][]roleMembership)
	var member string
	var membership roleMembership
	if err := d.each(ctx, membersQuery, []any{&member, &membership.role, &membership.set, &membership.inherit}, func() {
		state.memberOf[member] = append(state.memberOf[member], membership)
	}); err != nil {
		return fmt.Errorf("query role memberships: %w", err)
	}
	var database string
	if err := d.each(ctx, databasesQuery, []any{&database}, func() {
		state.Databases = append(state.Databases, database)
	}); err != nil {
		return fmt.Errorf("query databases: %w", err)
	}
	var row DatabaseAssignment
	if err := d.each(ctx, assignmentsQuery, []any{&row.Role, &row.Database, &row.RunAs}, func() {
		state.roleSettings = append(state.roleSettings, row)
		if row.RunAs != noRole {
			state.Assignments = append(state.Assignments, state.describeAssignment(row))
		}
	}); err != nil {
		return fmt.Errorf("query role settings: %w", err)
	}
	return nil
}

func (d *pgGroupDB) each(ctx context.Context, sql string, targets []any, use func()) error {
	rows, err := d.conn.Query(ctx, sql)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := rows.Scan(targets...); err != nil {
			return err
		}
		use()
	}
	return rows.Err()
}

func (d *pgGroupDB) objects(ctx context.Context, role, database string) (objects roleObjects, err error) {
	err = d.conn.QueryRow(ctx, roleObjectsQuery, database, role).Scan(&objects.owned, &objects.granted)
	if err != nil {
		return objects, fmt.Errorf("query the objects of the role: %w", err)
	}
	return objects, nil
}

// describeAssignment adds the group and the problem. When the role cannot be
// set, the server only warns at login and the session keeps its normal group.
func (s *GroupState) describeAssignment(a DatabaseAssignment) DatabaseAssignment {
	runAs, group := s.groupOfRole(a.RunAs)
	// A role of the system, such as pg_monitor, exists but is not listed.
	if runAs == nil && !strings.HasPrefix(a.RunAs, "pg_") {
		a.Problem = fmt.Sprintf("The role %s does not exist.", a.RunAs)
		return a
	}
	if group != nil {
		a.Group = group.Name
	}
	switch role, _ := s.groupOfRole(a.Role); {
	case role == nil || role.Superuser:
	case !role.CanLogin:
		a.Problem = fmt.Sprintf("%s cannot log in.", a.Role)
	case !s.canSetRole(a.Role, a.RunAs):
		a.Problem = fmt.Sprintf("%s cannot switch to %s: a membership is missing.", a.Role, a.RunAs)
	}
	return a
}

// isMember says whether role is a member of group, directly or not.
func (s *GroupState) isMember(role, group string) bool {
	return s.reaches(role, group, func(roleMembership) bool { return true })
}

// canSetRole says whether the memberships of role allow it to run as another.
func (s *GroupState) canSetRole(role, runAs string) bool {
	return s.reaches(role, runAs, func(m roleMembership) bool { return m.set })
}

func (s *GroupState) reaches(role, group string, use func(roleMembership) bool) bool {
	seen := map[string]bool{role: true}
	for queue := []string{role}; len(queue) > 0; queue = queue[1:] {
		if queue[0] == group {
			return true
		}
		for _, next := range s.memberOf[queue[0]] {
			if use(next) && !seen[next.role] {
				seen[next.role] = true
				queue = append(queue, next.role)
			}
		}
	}
	return false
}

// runsAs returns the role that is set for exactly this role and database.
func (s *GroupState) runsAs(role, database string) string {
	for _, a := range s.Assignments {
		if a.Role == role && a.Database == database {
			return a.RunAs
		}
	}
	return ""
}

// runsAsWithout returns the role that sessions run as when the setting for
// exactly this role and database is gone. The server looks at the settings of
// the role, then of the database, then of the whole cluster.
func (s *GroupState) runsAsWithout(role, database string) string {
	for _, place := range [][2]string{{role, ""}, {"", database}, {"", ""}} {
		for _, a := range s.roleSettings {
			if a.Role == place[0] && a.Database == place[1] {
				if a.RunAs == noRole {
					return role
				}
				return a.RunAs
			}
		}
	}
	return role
}

// planDatabase plans the assignment of a role in one database, or its removal.
func planDatabase(state *GroupState, change GroupChange) (*GroupPlan, error) {
	for _, name := range []struct{ what, value string }{{"role", change.Role}, {"database", change.Database}} {
		if err := checkName(name.what, name.value); err != nil {
			return nil, err
		}
	}
	role, _ := state.groupOfRole(change.Role)
	switch {
	case role == nil:
		return nil, fmt.Errorf("role %q %w", change.Role, ErrGroupNotFound)
	case change.Action == GroupAssignDatabase && !slices.Contains(state.Databases, change.Database):
		return nil, fmt.Errorf("database %q %w", change.Database, ErrGroupNotFound)
	case !state.CanManageRoles:
		return nil, invalidChange("the database account of Command Center must be a superuser")
	case role.Superuser:
		return nil, invalidChange("the group of a superuser cannot be changed here")
	case role.Name == state.Account:
		return nil, invalidChange("%s is the account of Command Center", role.Name)
	}
	current := state.runsAs(change.Role, change.Database)
	if change.CurrentRunAs != current {
		if current == "" {
			return nil, changedSinceRead("role %q has no setting for database %q any more", change.Role, change.Database)
		}
		return nil, changedSinceRead("role %q now runs as %q in database %q", change.Role, current, change.Database)
	}

	plan := &GroupPlan{Statements: []string{}, Changes: []SettingChange{}, Warnings: []string{}}
	alter := "ALTER ROLE " + quoteName(change.Role) + " IN DATABASE " + quoteName(change.Database)
	if change.Action == GroupUnassignDatabase {
		if current == "" {
			return nil, fmt.Errorf("setting of role %q for database %q %w", change.Role, change.Database, ErrGroupNotFound)
		}
		plan.Changes = append(plan.Changes, SettingChange{Name: "runs as", From: current, To: state.runsAsWithout(change.Role, change.Database)})
		plan.Statements = append(plan.Statements, alter+" RESET role")
		return plan, nil
	}

	if !role.CanLogin {
		return nil, invalidChange("role %q cannot log in, so the setting would have no effect", role.Name)
	}
	if err := plan.runAs(state, change); err != nil {
		return nil, err
	}
	plan.Changes = append(plan.Changes, SettingChange{Name: "runs as", From: current, To: change.RunAs})
	plan.Statements = append(plan.Statements, alter+" SET role = "+quoteName(change.RunAs))
	plan.Warnings = append(plan.Warnings, fmt.Sprintf(
		"New sessions of %s in %s have the rights of %s instead of their own. New tables belong to %s, and \"$user\" in search_path means %s.",
		change.Role, change.Database, change.RunAs, change.RunAs, change.RunAs))
	return plan, nil
}

// runAs checks the role to run as, and adds the statements that create it. An
// existing role is not granted here: that would let an administrator of Command
// Center give any rights to any role.
func (p *GroupPlan) runAs(state *GroupState, change GroupChange) error {
	if err := checkName("runAs", change.RunAs); err != nil {
		return err
	}
	runAs, group := state.groupOfRole(change.RunAs)
	name, login := quoteName(change.RunAs), quoteName(change.Role)

	if change.CreateRunAs {
		switch target := state.group(change.Group); {
		case strings.HasPrefix(change.RunAs, "pg_") || change.RunAs == noRole || change.RunAs == "public":
			return invalidChange("the role name %q is reserved", change.RunAs)
		case runAs != nil:
			return invalidChange("role %q already exists", change.RunAs)
		case change.Group == "":
			return invalidChange("group is required")
		case target == nil:
			return fmt.Errorf("resource group %q %w", change.Group, ErrGroupNotFound)
		case target.Name == adminGroup || target.Name == systemGroup:
			return invalidChange("%s cannot be used here", target.Name)
		}
		inherit := ""
		if role, _ := state.groupOfRole(change.Role); role.noInherit {
			inherit = " NOINHERIT"
		}
		p.Changes = append(p.Changes, SettingChange{Name: "resource group", To: change.Group})
		p.Statements = append(p.Statements, "CREATE ROLE "+name+" NOLOGIN"+inherit+" RESOURCE GROUP "+quoteName(change.Group))
		if change.CopyMemberships {
			for _, m := range state.memberOf[change.Role] {
				if !m.set || !m.inherit {
					return invalidChange("the membership of %q in %q is restricted, so it cannot be copied", change.Role, m.role)
				}
				p.Statements = append(p.Statements, "GRANT "+quoteName(m.role)+" TO "+name)
			}
		}
		p.Statements = append(p.Statements, "GRANT "+name+" TO "+login)
		return nil
	}

	switch {
	case runAs == nil:
		return fmt.Errorf("role %q %w", change.RunAs, ErrGroupNotFound)
	case change.CopyMemberships:
		return invalidChange("copyMemberships needs createRunAs")
	case change.RunAs == change.Role:
		return invalidChange("a role cannot run as itself")
	case change.RunAs == change.CurrentRunAs:
		return invalidChange("role %q already runs as %q in this database", change.Role, change.RunAs)
	case runAs.Superuser:
		return invalidChange("%q is a superuser", change.RunAs)
	case change.RunAs == state.Account:
		return invalidChange("%s is the account of Command Center", change.RunAs)
	case change.Group != group.Name:
		return changedSinceRead("role %q is now in group %q", change.RunAs, group.Name)
	case state.isMember(change.RunAs, change.Role):
		return invalidChange("%q is a member of %q, so it cannot also be the other way round", change.RunAs, change.Role)
	case !state.canSetRole(change.Role, change.RunAs):
		return invalidChange("%s cannot switch to %s yet. Run this SQL first, if %s may have all rights of %s: GRANT %s TO %s",
			change.Role, change.RunAs, change.Role, change.RunAs, name, login)
	}
	p.Changes = append(p.Changes, SettingChange{Name: "resource group", To: group.Name})
	return nil
}

// warnObjects says what the sessions lose. The server does not allow to give it
// back by making the two roles members of each other. There is no count: it
// changes all the time, and then the user could never confirm the warning.
func (p *GroupPlan) warnObjects(change GroupChange, objects roleObjects) {
	if objects.owned {
		p.Warnings = append(p.Warnings, fmt.Sprintf(
			"%s owns objects in %s. The sessions can use them only when %s has rights on them.",
			change.Role, change.Database, change.RunAs))
	}
	if objects.granted {
		p.Warnings = append(p.Warnings, fmt.Sprintf(
			"Objects in %s give rights to %s directly. The sessions do not have these rights unless %s gets them too.",
			change.Database, change.Role, change.RunAs))
	}
}

func quoteName(name string) string {
	return pgx.Identifier{name}.Sanitize()
}
