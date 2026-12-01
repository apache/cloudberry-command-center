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

package gp

import (
	"context"
	"errors"
	"fmt"
)

const (
	cancelQuery = `
	SELECT
		pg_cancel_backend(pid, 'cancelled by admin from console') as "Result"
	FROM
    	pg_stat_activity
	WHERE
		sess_id = :ssid
	`

	killQuery = `
	SELECT
    	pg_terminate_backend(pid, 'cancelled by admin from console') as "Result"
	FROM
    	pg_stat_activity
	WHERE
		sess_id = :ssid
	`

	moveToResourceGroupQuery = `
	SELECT
    	gp_toolkit.pg_resgroup_move_query(pid, :resgroup) as Result, pid as Pid
	FROM
    	pg_stat_activity
	WHERE
		sess_id = :ssid
	`
)

var ErrSessionNotFound = errors.New("session not found")

type cancelResult struct {
	Result bool `db:"Result"`
}

type cancelResultRows interface {
	Next() bool
	StructScan(interface{}) error
	Err() error
}

func CancelQuery(ctx context.Context, ssid int, kill bool) error {
	if db == nil {
		return fmt.Errorf("fail to connecto to database - not initialized")
	}
	params := map[string]interface{}{
		"ssid": ssid,
	}
	q := cancelQuery
	if kill {
		q = killQuery
	}
	rows, err := db.NamedExecQuery(ctx, q, params)
	if err != nil {
		return err
	}
	defer rows.Close()
	if err := readCancelResults(rows, ssid, kill); err != nil {
		return err
	}
	return rows.Close()
}

func readCancelResults(rows cancelResultRows, ssid int, kill bool) error {
	found := false
	for rows.Next() {
		var result cancelResult
		if err := rows.StructScan(&result); err != nil {
			return err
		}
		found = true
		if !result.Result {
			if kill {
				return fmt.Errorf("fail to terminate session %d after waiting 30 seconds", ssid)
			}
			return fmt.Errorf("try to cancel queries for session %d but failed", ssid)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("%w: %d", ErrSessionNotFound, ssid)
	}
	return nil
}

func MoveQueryToResourceGroup(ctx context.Context, ssid int, resgroup string) error {
	type pid struct {
		Result bool `db:"result"`
		Pid    int  `db:"pid"`
	}
	if db == nil {
		return fmt.Errorf("fail to connecto to database - not initialized")
	}
	params := map[string]interface{}{
		"ssid":     ssid,
		"resgroup": resgroup,
	}
	rows, err := db.NamedExecQuery(ctx, moveToResourceGroupQuery, params)
	if err != nil {
		return err
	}
	failedPids := make([]int, 0)
	for rows.Next() {
		p2 := &pid{}
		err = rows.StructScan(p2)
		if err != nil {
			return err
		}
		if !p2.Result {
			failedPids = append(failedPids, p2.Pid)
		}
	}
	err = rows.Close()
	if err != nil {
		return err
	}
	if rows.Err() != nil {
		return rows.Err()
	}
	if len(failedPids) > 0 {
		return fmt.Errorf("try to move queries for session %d to resource group %q but failed on pids: %d", ssid, resgroup, failedPids)
	}
	return nil
}
