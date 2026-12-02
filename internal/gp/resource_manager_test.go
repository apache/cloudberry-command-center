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
	"testing"
	"time"

	"github.com/apache/cloudberry-command-center/internal/config"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestResourceManagerConnectionFailureDoesNotConsumeDeadline(t *testing.T) {
	dbMutex.Lock()
	oldDB := db
	// An empty address list fails deterministically without network access.
	db = NewConnection(zap.NewNop().Sugar(), &config.PGConfig{}, nil)
	dbMutex.Unlock()
	t.Cleanup(func() {
		dbMutex.Lock()
		db = oldDB
		dbMutex.Unlock()
	})

	resetResourceManagerCache()
	t.Cleanup(resetResourceManagerCache)

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_, err := GetResourceManager(ctx)
	require.ErrorContains(t, err, "empty length of addrs")
	require.NoError(t, ctx.Err(), "database errors must return before the RPC deadline")
}

func TestResourceManagerIsCached(t *testing.T) {
	resetResourceManagerCache()
	oldQuery, oldNow := queryResourceManager, resourceManagerNow
	t.Cleanup(func() {
		queryResourceManager, resourceManagerNow = oldQuery, oldNow
		resetResourceManagerCache()
	})
	now := time.Unix(1_700_000_000, 0)
	resourceManagerNow = func() time.Time { return now }
	calls, fail := 0, true
	queryResourceManager = func(context.Context) (string, error) {
		calls++
		if fail {
			return "", errors.New("connection refused")
		}
		return "queue", nil
	}

	_, err := GetResourceManager(context.Background())
	require.Error(t, err)
	fail = false
	for i := 0; i < 3; i++ {
		mode, err := GetResourceManager(context.Background())
		require.NoError(t, err)
		require.Equal(t, "queue", mode)
	}
	require.Equal(t, 2, calls, "errors are not cached, successes are")

	now = now.Add(resourceManagerCacheTTL)
	_, err = GetResourceManager(context.Background())
	require.NoError(t, err)
	require.Equal(t, 3, calls, "an expired entry is refreshed")
}

func TestUsesResourceGroups(t *testing.T) {
	require.True(t, UsesResourceGroups("group"))
	require.True(t, UsesResourceGroups("group-v2"))
	require.False(t, UsesResourceGroups("queue"))
	require.False(t, UsesResourceGroups(""))
}
