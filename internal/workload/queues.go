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

	"github.com/jackc/pgx/v4"

	"github.com/apache/cloudberry-command-center/internal/config"
)

type QueueAttribute struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	TypeID int16  `json:"typeId,omitempty"`
}

type QueueUsage struct {
	CountValue  int     `json:"countValue"`
	CostValue   float64 `json:"costValue"`
	MemoryLimit float64 `json:"memoryLimit"`
	MemoryValue float64 `json:"memoryValue"`
	Waiters     int     `json:"waiters"`
	Holders     int     `json:"holders"`
}

type ResourceQueue struct {
	OID             uint64           `json:"oid"`
	Name            string           `json:"name"`
	CountLimit      float64          `json:"countLimit"`
	CostLimit       float64          `json:"costLimit"`
	Overcommit      bool             `json:"overcommit"`
	IgnoreCostLimit float64          `json:"ignoreCostLimit"`
	Usage           QueueUsage       `json:"usage"`
	Roles           []string         `json:"roles"`
	Attributes      []QueueAttribute `json:"attributes"`
}

func ListQueues(ctx context.Context, pg config.PGConfig) ([]ResourceQueue, error) {
	if len(pg.Addrs) == 0 {
		return nil, fmt.Errorf("no coordinator address configured")
	}
	dsn := config.ConnString(pg.Addrs[0], pg.DB, pg.User, pg.Password, pg.SSLMode, pg.SSLRootCert, pg.StatementTimeout)
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("connect to coordinator database: %w", err)
	}
	defer func() { _ = conn.Close(context.Background()) }()

	rows, err := conn.Query(ctx, `
SELECT q.oid::bigint, q.rsqname::text,
       q.rsqcountlimit::float8, q.rsqcostlimit::float8, q.rsqovercommit,
       q.rsqignorecostlimit::float8,
       COALESCE(s.rsqcountvalue, 0)::int,
       COALESCE(s.rsqcostvalue, 0)::float8,
       COALESCE(s.rsqmemorylimit, 0)::float8,
       COALESCE(s.rsqmemoryvalue, 0)::float8,
       COALESCE(s.rsqwaiters, 0)::int,
       COALESCE(s.rsqholders, 0)::int
FROM pg_resqueue q
LEFT JOIN gp_toolkit.gp_resqueue_status s ON s.queueid = q.oid
ORDER BY q.rsqname`)
	if err != nil {
		return nil, fmt.Errorf("query resource queues: %w", err)
	}
	queues := make([]ResourceQueue, 0)
	for rows.Next() {
		var queue ResourceQueue
		if err = rows.Scan(
			&queue.OID, &queue.Name, &queue.CountLimit, &queue.CostLimit, &queue.Overcommit,
			&queue.IgnoreCostLimit, &queue.Usage.CountValue, &queue.Usage.CostValue,
			&queue.Usage.MemoryLimit, &queue.Usage.MemoryValue, &queue.Usage.Waiters, &queue.Usage.Holders,
		); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan resource queue: %w", err)
		}
		queue.Roles = make([]string, 0)
		queue.Attributes = make([]QueueAttribute, 0)
		queues = append(queues, queue)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("read resource queues: %w", err)
	}
	rows.Close()

	byOID := make(map[uint64]int, len(queues))
	byName := make(map[string]int, len(queues))
	for i := range queues {
		byOID[queues[i].OID] = i
		byName[queues[i].Name] = i
	}

	roleRows, err := conn.Query(ctx, `
SELECT rolname::text, rolresqueue::bigint
FROM pg_roles
WHERE rolresqueue IS NOT NULL AND rolname !~ '^pg_'
ORDER BY rolname`)
	if err != nil {
		return nil, fmt.Errorf("query resource queue roles: %w", err)
	}
	for roleRows.Next() {
		var name string
		var queueOID uint64
		if err = roleRows.Scan(&name, &queueOID); err != nil {
			roleRows.Close()
			return nil, fmt.Errorf("scan resource queue role: %w", err)
		}
		if index, ok := byOID[queueOID]; ok {
			queues[index].Roles = append(queues[index].Roles, name)
		}
	}
	if err = roleRows.Err(); err != nil {
		roleRows.Close()
		return nil, fmt.Errorf("read resource queue roles: %w", err)
	}
	roleRows.Close()

	attributeRows, err := conn.Query(ctx, `
SELECT rsqname::text, resname, ressetting, restypid
FROM pg_resqueue_attributes
ORDER BY rsqname, restypid`)
	if err != nil {
		return nil, fmt.Errorf("query resource queue attributes: %w", err)
	}
	for attributeRows.Next() {
		var queueName string
		var attribute QueueAttribute
		if err := attributeRows.Scan(&queueName, &attribute.Name, &attribute.Value, &attribute.TypeID); err != nil {
			attributeRows.Close()
			return nil, fmt.Errorf("scan resource queue attribute: %w", err)
		}
		if index, ok := byName[queueName]; ok {
			queues[index].Attributes = append(queues[index].Attributes, attribute)
		}
	}
	if err := attributeRows.Err(); err != nil {
		attributeRows.Close()
		return nil, fmt.Errorf("read resource queue attributes: %w", err)
	}
	attributeRows.Close()
	return queues, nil
}
