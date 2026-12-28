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

package parameters

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jackc/pgconn"
	"github.com/jackc/pgx/v4"

	"github.com/apache/cloudberry-command-center/internal/auth"
	"github.com/apache/cloudberry-command-center/internal/config"
	"github.com/apache/cloudberry-command-center/internal/operations"
)

// Instance is a parameter on the coordinator (Content -1) or on the acting
// primary of a segment. Mirrors and the standby cannot be asked.
type Instance struct {
	Content int    `json:"content"`
	Host    string `json:"host"`
	// File is the value in the configuration files; nil when it is not set.
	File *string `json:"file"`
	// Running is the value in use, with its unit. On a segment, it can be the
	// one that the coordinator sent.
	Running string `json:"running"`
	// Pending is set when File is used only after a restart.
	Pending bool `json:"pending"`
	// applied is false when the server cannot take File over now.
	applied bool
	// other is the file that has the value, if it is not postgresql.conf.
	other string
}

func (i Instance) name() string {
	if i.Content == -1 {
		return "the coordinator"
	}
	return fmt.Sprintf("segment %d on %s", i.Content, i.Host)
}

// state is a parameter in the whole cluster.
type state struct {
	Parameter
	Instances []Instance // the coordinator first
}

// database reads the settings of the cluster.
type database interface {
	// States returns the named parameter, or without a name all that wait for a
	// restart.
	States(ctx context.Context, name string) ([]state, error)
	// Overrides lists the roles and databases that have a value of their own.
	Overrides(ctx context.Context, name string) ([]string, error)
	Close()
}

type coordinator struct{ conn *pgx.Conn }

func connect(ctx context.Context, pg config.PGConfig, settings map[string]string) (coordinator, error) {
	conn, err := auth.ConnectCoordinator(ctx, pg, func(cfg *pgx.ConnConfig) {
		// The timeout of Command Center would look like the one of the server.
		cfg.RuntimeParams = map[string]string{"application_name": "cloudberry-command-center-parameters"}
		for name, value := range settings {
			cfg.RuntimeParams[name] = value
		}
	})
	if err != nil {
		return coordinator{}, err
	}
	// Do not wait for a slot of a resource group. An error only means that this
	// server has no such setting.
	_, _ = conn.Exec(ctx, "SET gp_resource_group_bypass = on")
	return coordinator{conn}, nil
}

func (c coordinator) Close() { _ = c.conn.Close(context.Background()) }

// onAll runs a query on the coordinator, and then on all primaries. %s in it is
// where function returns its rows as r. It has to be two queries: the planner
// may run the coordinator's part of a UNION on a segment.
func (c coordinator) onAll(ctx context.Context, query, function, name string, scan func(rows pgx.Rows) error) error {
	for _, source := range []string{
		"(SELECT gp_execution_segment() AS content, " + function + " AS r) s",
		"(SELECT gp_execution_segment() AS content, " + function + " AS r FROM gp_dist_random('gp_id')) s",
	} {
		rows, err := c.conn.Query(ctx, fmt.Sprintf(query, source), name)
		if err != nil {
			return err
		}
		for rows.Next() {
			if err = scan(rows); err != nil {
				rows.Close()
				return err
			}
		}
		if err = rows.Err(); err != nil {
			return err
		}
	}
	return nil
}

func (c coordinator) States(ctx context.Context, name string) ([]state, error) {
	hosts := map[int]string{}
	rows, err := c.conn.Query(ctx, "SELECT content::int, hostname::text FROM gp_segment_configuration WHERE role = 'p'")
	if err != nil {
		return nil, fmt.Errorf("read gp_segment_configuration: %w", err)
	}
	for rows.Next() {
		var content int
		var host string
		if err = rows.Scan(&content, &host); err != nil {
			return nil, err
		}
		hosts[content] = host
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("read gp_segment_configuration: %w", err)
	}

	files, err := c.files(ctx, name)
	if err != nil {
		return nil, err
	}

	var states []state
	err = c.onAll(ctx, `
		SELECT content::int, (r).name, (r).vartype, (r).context, COALESCE((r).unit, ''), COALESCE((r).min_val, ''),
			COALESCE((r).max_val, ''), COALESCE((r).enumvals, '{}'), COALESCE((r).boot_val, ''), COALESCE((r).short_desc, ''),
			COALESCE((r).setting, ''), (r).source, (r).pending_restart
		FROM %s
		WHERE CASE WHEN $1::text = '' THEN (r).pending_restart ELSE (r).name = $1::text END
		ORDER BY 2, 1`, "pg_show_all_settings()", name, func(rows pgx.Rows) error {
		var p Parameter
		var i Instance
		var source string
		if err = rows.Scan(&i.Content, &p.Name, &p.Type, &p.Context, &p.Unit, &p.Min, &p.Max, &p.Enum, &p.Default,
			&p.Description, &i.Running, &source, &i.Pending); err != nil {
			return err
		}
		i.Host, i.Running, p.Default, i.applied = hosts[i.Content], p.Show(i.Running), p.Show(p.Default), true
		if entry, ok := files[fileKey{i.Content, strings.ToLower(p.Name)}]; ok {
			i.File, i.applied, i.other = &entry.value, entry.applied, entry.other
		} else if source != "configuration file" {
			// The server does not take the mark back when a value that was never
			// used is removed from the file.
			i.Pending = false
		}
		if name == "" && !i.Pending {
			return nil
		}
		at := slices.IndexFunc(states, func(st state) bool { return st.Name == p.Name })
		if at < 0 {
			at = len(states)
			states = append(states, state{Parameter: p})
		}
		states[at].Instances = append(states[at].Instances, i)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read the settings: %w", err)
	}
	return states, nil
}

type fileKey struct {
	content int
	name    string
}

type fileEntry struct {
	value   string
	applied bool
	other   string
}

// brokenFileError means that a server cannot read its configuration files.
type brokenFileError string

func (e brokenFileError) Error() string { return string(e) }

// files returns the values in the configuration files. The last one wins.
func (c coordinator) files(ctx context.Context, name string) (map[fileKey]fileEntry, error) {
	entries := map[fileKey]fileEntry{}
	err := c.onAll(ctx, `
		SELECT content::int, COALESCE((r).name, ''), COALESCE((r).setting, ''), (r).applied, COALESCE((r).error, ''),
			COALESCE((r).sourcefile, ''), COALESCE((r).sourceline, 0)
		FROM %s
		WHERE $1::text = '' OR (r).name IS NULL OR lower((r).name) = lower($1::text)
		ORDER BY 1, (r).seqno`, "pg_show_all_file_settings()", name, func(rows pgx.Rows) error {
		var key fileKey
		var entry fileEntry
		var problem, file string
		var line int
		if err := rows.Scan(&key.content, &key.name, &entry.value, &entry.applied, &problem, &file, &line); err != nil {
			return err
		}
		if key.name == "" {
			return brokenFileError(fmt.Sprintf("%s has an error in line %d (content %d): %s. The server ignores the whole file.", file, line, key.content, problem))
		}
		if filepath.Base(file) != "postgresql.conf" {
			entry.other = file
		}
		key.name = strings.ToLower(key.name)
		if earlier := entries[key]; entry.other == "" {
			entry.other = earlier.other
		}
		entries[key] = entry
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read the configuration files: %w", err)
	}
	return entries, nil
}

func (c coordinator) Overrides(ctx context.Context, name string) ([]string, error) {
	rows, err := c.conn.Query(ctx, `
		SELECT COALESCE(r.rolname::text, ''), COALESCE(d.datname::text, ''), split_part(entry, '=', 1), substr(entry, strpos(entry, '=') + 1)
		FROM pg_db_role_setting s CROSS JOIN LATERAL unnest(s.setconfig) entry
			LEFT JOIN pg_roles r ON r.oid = s.setrole LEFT JOIN pg_database d ON d.oid = s.setdatabase
		ORDER BY 1, 2`)
	if err != nil {
		return nil, fmt.Errorf("read the settings of roles and databases: %w", err)
	}
	defer rows.Close()
	var overrides []string
	for rows.Next() {
		var role, database, entry, value string
		if err := rows.Scan(&role, &database, &entry, &value); err != nil {
			return nil, err
		}
		if !strings.EqualFold(entry, name) {
			continue
		}
		var parts []string
		if role != "" {
			parts = append(parts, "role "+role)
		}
		if database != "" {
			parts = append(parts, "database "+database)
		}
		if len(parts) == 0 {
			parts = []string{"all roles"}
		}
		overrides = append(overrides, fmt.Sprintf("%s: %s", strings.Join(parts, " in "), value))
	}
	return overrides, rows.Err()
}

// try opens a session that has the value and uses the segments. It finds what
// the range does not tell, such as a tablespace that does not exist, before the
// value is in a file and every session gets it. refused is the answer of the server.
func try(ctx context.Context, pg config.PGConfig, name, value string) (refused string, err error) {
	c, err := connect(ctx, pg, map[string]string{name: value})
	if err == nil {
		defer c.Close()
		_, err = c.conn.Exec(ctx, "SELECT count(*) FROM gp_dist_random('gp_id')")
	}
	var answer *pgconn.PgError
	if errors.As(err, &answer) {
		return strings.TrimSpace(answer.Message + " " + answer.Detail), nil
	}
	return "", err
}

// common returns the value that all of them have in the file.
func common(instances []Instance) (value *string, mixed bool) {
	if len(instances) == 0 {
		return nil, false
	}
	value = instances[0].File
	return value, slices.ContainsFunc(instances, func(i Instance) bool { return !same(i.File, value) })
}

func unavailable(err error) error {
	var broken brokenFileError
	if errors.As(err, &broken) {
		return operations.UnavailableError(broken)
	}
	return operations.UnavailableError(fmt.Sprintf("Command Center cannot read the settings of all segments: %v", err))
}
