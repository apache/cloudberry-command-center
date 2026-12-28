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
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testAssignmentState() *GroupState {
	member := func(role string) roleMembership { return roleMembership{role: role, set: true, inherit: true} }
	login := func(name string) GroupRole { return GroupRole{Name: name, CanLogin: true} }
	return &GroupState{
		Account: "cc", CanManageRoles: true, Databases: []string{"dw", `we"ird`},
		Groups: []*ResourceGroup{
			testGroup(adminGroup, 10, GroupRole{Name: "gpadmin", Superuser: true, CanLogin: true}),
			testGroup(systemGroup, 10),
			testGroup(defaultGroup, 20, login("etl"), login("bob"), login("cc"), GroupRole{Name: "team"}, login("child")),
			testGroup("batch", 20, GroupRole{Name: "etl_batch"}, GroupRole{Name: "etl_other"}),
		},
		Assignments: []DatabaseAssignment{
			{Role: "bob", Database: "dw", RunAs: "etl_batch", Group: "batch"},
			{Role: "child", Database: "dw", RunAs: "etl_batch", Group: "batch"},
		},
		memberOf: map[string][]roleMembership{
			"etl": {member("team"), member("etl_other")}, "bob": {member("etl_batch"), member("etl_other")}, "child": {member("etl")},
		},
	}
}

func TestPlanDatabaseAssignment(t *testing.T) {
	const rights = "have the rights of"
	for name, tc := range map[string]struct {
		change     GroupChange
		statements []string
		warnings   []string
	}{
		"new role": {
			change: GroupChange{Role: "etl", Database: `we"ird`, RunAs: `etl"x`, Group: "batch", CreateRunAs: true, CopyMemberships: true},
			statements: []string{
				`CREATE ROLE "etl""x" NOLOGIN RESOURCE GROUP "batch"`, `GRANT "team" TO "etl""x"`, `GRANT "etl_other" TO "etl""x"`, `GRANT "etl""x" TO "etl"`,
				`ALTER ROLE "etl" IN DATABASE "we""ird" SET role = "etl""x"`,
			},
			warnings: []string{rights},
		},
		"new role without memberships": {
			change: GroupChange{Role: "etl", Database: "dw", RunAs: "x", Group: "batch", CreateRunAs: true},
			statements: []string{
				`CREATE ROLE "x" NOLOGIN RESOURCE GROUP "batch"`, `GRANT "x" TO "etl"`, `ALTER ROLE "etl" IN DATABASE "dw" SET role = "x"`,
			},
			warnings: []string{rights},
		},
		"role that is granted": {
			change:     GroupChange{Role: "bob", Database: `we"ird`, RunAs: "etl_batch", Group: "batch"},
			statements: []string{`ALTER ROLE "bob" IN DATABASE "we""ird" SET role = "etl_batch"`},
			warnings:   []string{rights},
		},
		"another role than now": {
			change:     GroupChange{Role: "bob", Database: "dw", CurrentRunAs: "etl_batch", RunAs: "etl_other", Group: "batch"},
			statements: []string{`ALTER ROLE "bob" IN DATABASE "dw" SET role = "etl_other"`},
			warnings:   []string{rights},
		},
		"remove": {
			change:     GroupChange{Action: GroupUnassignDatabase, Role: "bob", Database: "dw", CurrentRunAs: "etl_batch"},
			statements: []string{`ALTER ROLE "bob" IN DATABASE "dw" RESET role`},
		},
	} {
		t.Run(name, func(t *testing.T) {
			if tc.change.Action == "" {
				tc.change.Action = GroupAssignDatabase
			}
			state := testAssignmentState()
			plan, err := planChange(state, tc.change)
			require.NoError(t, err)
			assert.Equal(t, tc.statements, plan.Statements)
			require.Len(t, plan.Warnings, len(tc.warnings))
			for i, warning := range tc.warnings {
				assert.Contains(t, plan.Warnings[i], warning)
			}
		})
	}
}

func TestPlanDatabaseAssignmentRefused(t *testing.T) {
	for name, tc := range map[string]struct {
		edit func(*GroupChange, *GroupState)
		err  error
		text string
	}{
		"unknown role":       {func(c *GroupChange, _ *GroupState) { c.Role = "x" }, ErrGroupNotFound, `role "x"`},
		"unknown database":   {func(c *GroupChange, _ *GroupState) { c.Database = "x" }, ErrGroupNotFound, `database "x"`},
		"no rights":          {func(_ *GroupChange, s *GroupState) { s.CanManageRoles = false }, ErrGroupChangeInvalid, "must be a superuser"},
		"superuser":          {func(c *GroupChange, _ *GroupState) { c.Role = "gpadmin" }, ErrGroupChangeInvalid, "superuser"},
		"own account":        {func(c *GroupChange, _ *GroupState) { c.Role = "cc" }, ErrGroupChangeInvalid, "account of Command Center"},
		"no login":           {func(c *GroupChange, _ *GroupState) { c.Role = "team" }, ErrGroupChangeInvalid, "cannot log in"},
		"set meanwhile":      {func(c *GroupChange, _ *GroupState) { c.Role = "bob" }, ErrGroupChangeConflict, `runs as "etl_batch"`},
		"reset meanwhile":    {func(c *GroupChange, _ *GroupState) { c.CurrentRunAs = "x" }, ErrGroupChangeConflict, "any more"},
		"unknown run as":     {func(c *GroupChange, _ *GroupState) { c.RunAs = "x" }, ErrGroupNotFound, `role "x"`},
		"itself":             {func(c *GroupChange, _ *GroupState) { c.RunAs = "etl" }, ErrGroupChangeInvalid, "as itself"},
		"to a superuser":     {func(c *GroupChange, _ *GroupState) { c.RunAs = "gpadmin" }, ErrGroupChangeInvalid, "superuser"},
		"to the own account": {func(c *GroupChange, _ *GroupState) { c.RunAs, c.Group = "cc", defaultGroup }, ErrGroupChangeInvalid, "account of Command Center"},
		"group changed":      {func(c *GroupChange, _ *GroupState) { c.Group = defaultGroup }, ErrGroupChangeConflict, `group "batch"`},
		"member of role":     {func(c *GroupChange, _ *GroupState) { c.RunAs, c.Group = "child", defaultGroup }, ErrGroupChangeInvalid, "other way round"},
		"same as now": {func(c *GroupChange, _ *GroupState) { c.Role, c.CurrentRunAs, c.RunAs = "bob", "etl_batch", "etl_batch" },
			ErrGroupChangeInvalid, "already runs as"},
		"not granted":         {func(c *GroupChange, _ *GroupState) { c.RunAs = "etl_batch" }, ErrGroupChangeInvalid, `GRANT "etl_batch" TO "etl"`},
		"granted without SET": {func(_ *GroupChange, s *GroupState) { s.memberOf["etl"][1].set = false }, ErrGroupChangeInvalid, "cannot switch to"},
		"copy a restricted membership": {func(c *GroupChange, s *GroupState) {
			c.CreateRunAs, c.CopyMemberships, c.RunAs = true, true, "x"
			s.memberOf["etl"][0].inherit = false
		}, ErrGroupChangeInvalid, "cannot be copied"},
		"remove from a superuser": {func(c *GroupChange, _ *GroupState) { c.Action, c.Role = GroupUnassignDatabase, "gpadmin" },
			ErrGroupChangeInvalid, "superuser"},
		"remove what is not set": {func(c *GroupChange, _ *GroupState) { c.Action = GroupUnassignDatabase }, ErrGroupNotFound, "setting"},
		"create existing":        {func(c *GroupChange, _ *GroupState) { c.CreateRunAs = true }, ErrGroupChangeInvalid, "already exists"},
		"create reserved":        {func(c *GroupChange, _ *GroupState) { c.CreateRunAs, c.RunAs = true, "pg_x" }, ErrGroupChangeInvalid, "reserved"},
		"create in admin_group": {func(c *GroupChange, _ *GroupState) { c.CreateRunAs, c.RunAs, c.Group = true, "x", adminGroup },
			ErrGroupChangeInvalid, "cannot be used"},
		"create in unknown group": {func(c *GroupChange, _ *GroupState) { c.CreateRunAs, c.RunAs, c.Group = true, "x", "y" },
			ErrGroupNotFound, `resource group "y"`},
	} {
		t.Run(name, func(t *testing.T) {
			change := GroupChange{Action: GroupAssignDatabase, Role: "etl", Database: "dw", RunAs: "etl_other", Group: "batch"}
			state := testAssignmentState()
			tc.edit(&change, state)
			_, err := planChange(state, change)
			require.ErrorIs(t, err, tc.err)
			assert.Contains(t, err.Error(), tc.text)
		})
	}
}

func TestDescribeAssignment(t *testing.T) {
	state := testAssignmentState()
	for name, tc := range map[string]struct {
		role, runAs, group, problem string
	}{
		"in effect":            {"bob", "etl_batch", "batch", ""},
		"through another role": {"child", "team", defaultGroup, ""},
		"no member":            {"etl", "etl_batch", "batch", "etl cannot switch to etl_batch: a membership is missing."},
		"superuser":            {"gpadmin", "etl_batch", "batch", ""},
		"all roles":            {"", "etl_batch", "batch", ""},
		"role does not exist":  {"bob", "gone", "", "The role gone does not exist."},
		"role of the system":   {"bob", "pg_monitor", "", "bob cannot switch to pg_monitor: a membership is missing."},
	} {
		t.Run(name, func(t *testing.T) {
			got := state.describeAssignment(DatabaseAssignment{Role: tc.role, Database: "dw", RunAs: tc.runAs})
			assert.Equal(t, tc.group, got.Group)
			assert.Equal(t, tc.problem, got.Problem)
		})
	}
}

func TestPlanNoInherit(t *testing.T) {
	state := testAssignmentState()
	role, _ := state.groupOfRole("etl")
	role.noInherit = true
	plan, err := planChange(state, GroupChange{Action: GroupAssignDatabase, Role: "etl", Database: "dw", RunAs: "x", Group: "batch", CreateRunAs: true})
	require.NoError(t, err)
	assert.Equal(t, `CREATE ROLE "x" NOLOGIN NOINHERIT RESOURCE GROUP "batch"`, plan.Statements[0])
}

func TestRemovalShowsTheNextSetting(t *testing.T) {
	change := GroupChange{Action: GroupUnassignDatabase, Role: "bob", Database: "dw", CurrentRunAs: "etl_batch"}
	settings := []DatabaseAssignment{
		{RunAs: "everywhere"},
		{Database: "dw", RunAs: "database"},
		{Role: "bob", RunAs: noRole},
		{Role: "bob", Database: "other", RunAs: "x"},
	}
	for count, want := range map[int]string{0: "bob", 1: "everywhere", 2: "database", 4: "bob"} {
		state := testAssignmentState()
		state.roleSettings = settings[:count]
		plan, err := planChange(state, change)
		require.NoError(t, err)
		assert.Equal(t, want, plan.Changes[0].To)
	}
}

// fakeAssignmentDB lets the memberships change between the preview and the change.
type fakeAssignmentDB struct {
	fakeGroupDB
	current *GroupState
	found   roleObjects
}

func (f *fakeAssignmentDB) state(context.Context) (*GroupState, error) { return f.current, nil }

func (f *fakeAssignmentDB) objects(context.Context, string, string) (roleObjects, error) {
	return f.found, nil
}

func TestApplyDatabaseAssignment(t *testing.T) {
	db := &fakeAssignmentDB{current: testAssignmentState(), found: roleObjects{owned: true, granted: true}}
	service := &GroupService{open: func(context.Context) (groupDB, error) { return db, nil }}
	change := GroupChange{Action: GroupAssignDatabase, Role: "etl", Database: "dw", RunAs: "x", Group: "batch", CreateRunAs: true, CopyMemberships: true}
	plan, err := service.Preview(context.Background(), change)
	require.NoError(t, err)
	require.Len(t, plan.Warnings, 3)
	assert.Contains(t, plan.Warnings[1], "owns objects in dw")
	assert.Contains(t, plan.Warnings[2], "give rights to etl directly")
	change.ConfirmedStatements, change.ConfirmedWarnings = plan.Statements, plan.Warnings

	before := db.current.memberOf["etl"]
	db.current.memberOf["etl"] = append(before[:2:2], roleMembership{role: "finance", set: true, inherit: true})
	_, err = service.Apply(context.Background(), change)
	require.ErrorIs(t, err, ErrGroupChangeConflict)
	assert.Empty(t, db.executed)

	db.current.memberOf["etl"] = before
	result, err := service.Apply(context.Background(), change)
	require.NoError(t, err)
	assert.Equal(t, StatementApplied, result.Outcome)
	assert.Equal(t, plan.Statements, db.executed)
}
