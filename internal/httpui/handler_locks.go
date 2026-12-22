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
	"context"
	"fmt"
	"net/http"
	"sort"
	"time"

	pbm "github.com/apache/cloudberry-command-center/api/proto/agent_coordinator"
	pbc "github.com/apache/cloudberry-command-center/api/proto/common"
	"github.com/apache/cloudberry-command-center/internal/gp"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const lockSessionsPageSize int64 = 500

// LockQueryKey identifies a running query so the UI can reuse the existing
// terminate-query action.
type LockQueryKey struct {
	Ssid int32 `json:"ssid"`
	Ccnt int32 `json:"ccnt"`
}

// LockTreeNode is one session in a blocking tree. A node with children is a
// blocker; a node with Blocked set is waiting on its parent.
type LockTreeNode struct {
	SessionID       int64           `json:"sessionId"`
	TMID            int64           `json:"tmId"`
	PID             int64           `json:"pid"`
	User            string          `json:"user"`
	Database        string          `json:"database"`
	Host            string          `json:"host"`
	ApplicationName string          `json:"applicationName"`
	State           string          `json:"state"`
	Blocked         bool            `json:"blocked"`
	BlockedBySessID int64           `json:"blockedBySessId"`
	BlockedLevel    int             `json:"blockedLevel"`
	WaitSeconds     float64         `json:"waitSeconds"`
	WaitMode        string          `json:"waitMode"`
	LockedItem      string          `json:"lockedItem"`
	LockedMode      string          `json:"lockedMode"`
	QueryText       string          `json:"queryText"`
	QueryKey        *LockQueryKey   `json:"queryKey,omitempty"`
	Children        []*LockTreeNode `json:"children"`
}

type LocksSummary struct {
	BlockedSessions int `json:"blockedSessions"`
	BlockingChains  int `json:"blockingChains"`
	WaitingLocks    int `json:"waitingLocks"`
	TotalLocks      int `json:"totalLocks"`
}

type LocksResponse struct {
	Summary LocksSummary    `json:"summary"`
	Tree    []*LockTreeNode `json:"tree"`
	Locks   []gp.LockDetail `json:"locks"`
	// LocksTruncated is true when Locks holds only the first maxLockRows
	// rows. Summary still counts every row.
	LocksTruncated bool `json:"locksTruncated"`
}

// maxLockRows caps the lock rows sent to the browser. A busy cluster can hold
// tens of thousands of locks, and the page filters and sorts them in memory.
const maxLockRows = 5000

// capLockRows returns at most limit rows, waiting locks first, so the rows
// that explain a block are kept when the list is cut. The order inside each
// group does not change.
func capLockRows(locks []gp.LockDetail, limit int) ([]gp.LockDetail, bool) {
	if len(locks) <= limit {
		return locks, false
	}
	result := make([]gp.LockDetail, 0, limit)
	for _, granted := range []bool{false, true} {
		for _, lock := range locks {
			if len(result) == limit {
				return result, true
			}
			if lock.Granted == granted {
				result = append(result, lock)
			}
		}
	}
	return result, true
}

// listAllSessionsForLocks pages through all sessions, including system
// sessions. A blocker can be a system user (for example gpadmin), so a
// default, non-system session query would miss the root of the tree.
func (s *Server) listAllSessionsForLocks(ctx context.Context) ([]*pbc.SessionState, error) {
	all := make([]*pbc.SessionState, 0)
	token := ""
	seenTokens := map[string]bool{}

	for {
		if seenTokens[token] {
			return nil, fmt.Errorf("repeated session page token %q", token)
		}
		seenTokens[token] = true

		resp, err := s.grpcServer.GetGPSessions(ctx, &pbm.GetGPSessionsReq{
			ShowSystem:    true,
			ShowQueryType: pbm.RunningQueryType_RQT_TOP,
			PageSize:      lockSessionsPageSize,
			PageToken:     token,
		})
		if err != nil {
			return nil, err
		}
		all = append(all, resp.GetSessionsState()...)
		token = resp.GetNextPageToken()
		if token == "" {
			return all, nil
		}
	}
}

func secondsSinceTimestamp(ts *timestamppb.Timestamp, now time.Time) float64 {
	if ts == nil || (ts.GetSeconds() == 0 && ts.GetNanos() == 0) {
		return 0
	}
	seconds := now.Sub(ts.AsTime()).Seconds()
	if seconds < 0 {
		return 0
	}
	return seconds
}

func lockNodeFromSession(state *pbc.SessionState, now time.Time) *LockTreeNode {
	if state == nil || state.GetSessionKey() == nil || state.GetSessionInfo() == nil {
		return nil
	}
	id := state.GetSessionKey().GetSessId()
	// Background sessions share sess_id -1, so they cannot key the graph.
	if id <= 0 {
		return nil
	}

	si := state.GetSessionInfo()
	blockedBy := si.GetBlockedBySessId()
	node := &LockTreeNode{
		SessionID:       id,
		TMID:            state.GetSessionKey().GetTmId(),
		PID:             si.GetPid(),
		User:            si.GetUser(),
		Database:        si.GetDatabase(),
		Host:            state.GetHostname(),
		ApplicationName: si.GetApplicationName(),
		State:           si.GetState(),
		Blocked:         blockedBy > 0,
		BlockedBySessID: blockedBy,
		WaitMode:        si.GetWaitMode(),
		LockedItem:      si.GetLockedItem(),
		LockedMode:      si.GetLockedMode(),
		QueryText:       state.GetRunningQueryInfo().GetQueryText(),
		Children:        make([]*LockTreeNode, 0),
	}

	// state_change is the best available indication of how long the session
	// has been waiting; fall back to query_start when it is unset.
	if blockedBy > 0 {
		node.WaitSeconds = secondsSinceTimestamp(si.GetStateChange(), now)
		if node.WaitSeconds == 0 {
			node.WaitSeconds = secondsSinceTimestamp(si.GetQueryStart(), now)
		}
	}

	if rq := state.GetRunningQuery(); rq != nil && (rq.GetSsid() != 0 || rq.GetCcnt() != 0) {
		node.QueryKey = &LockQueryKey{Ssid: rq.GetSsid(), Ccnt: rq.GetCcnt()}
	}
	return node
}

// buildLockTree links sessions by blocked_by_sess_id and returns only the
// connected components that contain at least one blocked session. It also
// returns the number of blocked sessions.
func buildLockTree(states []*pbc.SessionState, now time.Time) ([]*LockTreeNode, int) {
	nodes := make(map[int64]*LockTreeNode, len(states))
	blockedCount := 0
	for _, state := range states {
		node := lockNodeFromSession(state, now)
		if node == nil {
			continue
		}
		nodes[node.SessionID] = node
		if node.Blocked {
			blockedCount++
		}
	}

	// Attach blocked sessions to their blocker. A missing blocker (for example
	// a session that disappeared between snapshots) leaves the node as a root.
	for _, node := range nodes {
		if !node.Blocked || node.BlockedBySessID == node.SessionID {
			continue
		}
		if parent, ok := nodes[node.BlockedBySessID]; ok {
			parent.Children = append(parent.Children, node)
		}
	}

	visited := make(map[int64]bool, len(nodes))
	var walk func(node *LockTreeNode, depth int)
	walk = func(node *LockTreeNode, depth int) {
		if visited[node.SessionID] {
			return
		}
		visited[node.SessionID] = true
		node.BlockedLevel = depth
		sort.SliceStable(node.Children, func(i, j int) bool {
			if node.Children[i].WaitSeconds != node.Children[j].WaitSeconds {
				return node.Children[i].WaitSeconds > node.Children[j].WaitSeconds
			}
			return node.Children[i].SessionID < node.Children[j].SessionID
		})
		kept := make([]*LockTreeNode, 0, len(node.Children))
		for _, child := range node.Children {
			// Drop edges that would point back into an already visited path.
			// This also removes blocked_by cycles from the response so neither
			// JSON encoding nor the UI Tree can recurse forever.
			if visited[child.SessionID] {
				continue
			}
			kept = append(kept, child)
			walk(child, depth+1)
		}
		node.Children = kept
	}

	roots := make([]*LockTreeNode, 0)
	// Natural roots: blockers with no blocker themselves, plus blocked
	// sessions whose blocker is missing from the snapshot.
	for _, node := range nodes {
		parentExists := false
		if node.BlockedBySessID > 0 {
			_, parentExists = nodes[node.BlockedBySessID]
		}
		if !parentExists && (node.Blocked || len(node.Children) > 0) {
			roots = append(roots, node)
		}
	}
	sort.SliceStable(roots, func(i, j int) bool {
		return roots[i].SessionID < roots[j].SessionID
	})
	for _, root := range roots {
		walk(root, 0)
	}

	// A malformed snapshot could contain a blocked_by cycle. Pick up any
	// remaining connected nodes as roots so they are not silently hidden.
	remaining := make([]*LockTreeNode, 0)
	for _, node := range nodes {
		remaining = append(remaining, node)
	}
	sort.SliceStable(remaining, func(i, j int) bool {
		return remaining[i].SessionID < remaining[j].SessionID
	})
	for _, node := range remaining {
		if visited[node.SessionID] || (!node.Blocked && len(node.Children) == 0) {
			continue
		}
		roots = append(roots, node)
		walk(node, 0)
	}

	return roots, blockedCount
}

// resolveLockedItemNames replaces numeric relation OIDs (which the session
// lister gets when the relation belongs to another database) with the
// schema-qualified relation name from the lock detail snapshot.
func resolveLockedItemNames(tree []*LockTreeNode, locks []gp.LockDetail) {
	names := make(map[string]string)
	for _, lock := range locks {
		if lock.RelationOID == "" || lock.Relation == "" {
			continue
		}
		name := lock.Relation
		if lock.Schema != "" {
			name = lock.Schema + "." + lock.Relation
		}
		names[lock.Database+"|"+lock.RelationOID] = name
	}

	var walk func(nodes []*LockTreeNode)
	walk = func(nodes []*LockTreeNode) {
		for _, node := range nodes {
			if name, ok := names[node.Database+"|"+node.LockedItem]; ok {
				node.LockedItem = name
			} else if name, ok := names["|"+node.LockedItem]; ok {
				// Shared-catalog locks are read once without a database.
				node.LockedItem = name
			}
			walk(node.Children)
		}
	}
	walk(tree)
}

// handleGetLocks handles GET /api/locks.
func (s *Server) handleGetLocks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !s.grpcServerReady(w) {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()

	sessions, err := s.listAllSessionsForLocks(ctx)
	if err != nil {
		s.logger.Errorf("UI GetLocks sessions error: %v", err)
		writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("error: %v", err))
		return
	}

	tree, blockedSessions := buildLockTree(sessions, time.Now())

	locks, err := gp.GetLockDetails(ctx)
	if err != nil {
		s.logger.Errorf("UI GetLockDetails error: %v", err)
		writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("error: %v", err))
		return
	}
	resolveLockedItemNames(tree, locks)

	waitingLocks := 0
	for _, lock := range locks {
		if !lock.Granted {
			waitingLocks++
		}
	}

	rows, truncated := capLockRows(locks, maxLockRows)
	writeJSON(w, http.StatusOK, LocksResponse{
		Summary: LocksSummary{
			BlockedSessions: blockedSessions,
			BlockingChains:  len(tree),
			WaitingLocks:    waitingLocks,
			TotalLocks:      len(locks),
		},
		Tree:           tree,
		Locks:          rows,
		LocksTruncated: truncated,
	})
}
