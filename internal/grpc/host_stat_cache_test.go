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

package grpc

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTTLCacheLoadsOnceUntilExpired(t *testing.T) {
	var mu sync.Mutex
	now := time.Unix(1000, 0)
	cache := ttlCache[int]{now: func() time.Time { mu.Lock(); defer mu.Unlock(); return now }}
	var loads atomic.Int32
	load := func(context.Context) int { return int(loads.Add(1)) }

	value, ok := cache.get(context.Background(), time.Minute, time.Second, load)
	require.True(t, ok)
	assert.Equal(t, 1, value)
	value, _ = cache.get(context.Background(), time.Minute, time.Second, load)
	assert.Equal(t, 1, value)
	assert.Equal(t, int32(1), loads.Load())

	mu.Lock()
	now = now.Add(2 * time.Minute)
	mu.Unlock()
	// Expired: the stale value is served while one refresh runs.
	value, _ = cache.get(context.Background(), time.Minute, time.Second, load)
	assert.Equal(t, 1, value)
	assert.Eventually(t, func() bool {
		v, _ := cache.get(context.Background(), time.Minute, time.Second, load)
		return v == 2
	}, time.Second, 5*time.Millisecond)
	assert.Equal(t, int32(2), loads.Load())
}

func TestTTLCacheRunsOneRefreshAtATime(t *testing.T) {
	var cache ttlCache[int]
	release := make(chan struct{})
	var loads atomic.Int32
	load := func(context.Context) int {
		loads.Add(1)
		<-release
		return 7
	}
	var wg sync.WaitGroup
	results := make([]int, 10)
	for i := range results {
		wg.Go(func() {
			results[i], _ = cache.get(context.Background(), time.Minute, time.Second, load)
		})
	}
	time.Sleep(20 * time.Millisecond)
	close(release)
	wg.Wait()
	assert.Equal(t, int32(1), loads.Load())
	for _, result := range results {
		assert.Equal(t, 7, result)
	}
}

func TestTTLCacheFirstCallerStopsAtContextDeadline(t *testing.T) {
	var cache ttlCache[int]
	release := make(chan struct{})
	defer close(release)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, ok := cache.get(ctx, time.Minute, time.Second, func(loadCtx context.Context) int {
		select {
		case <-release:
		case <-loadCtx.Done():
		}
		return 1
	})
	assert.False(t, ok)
	assert.Less(t, time.Since(start), 500*time.Millisecond)
}

func TestProbePXFServiceStopsWhenContextEnds(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}))
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	status := probePXFService(ctx, server.URL)
	assert.Less(t, time.Since(start), time.Second)
	assert.False(t, status.Reachable)
	assert.Equal(t, int32(1), calls.Load(), "a failed health call ends the probe")
}

func TestCachedPXFStatusReturnsCopies(t *testing.T) {
	t.Setenv("PXF_ACTUATOR_URL", "http://127.0.0.1:1")
	server := &GetQueryInfoServer{}
	first := server.cachedPXFStatus(context.Background())
	require.NotNil(t, first)
	first.Status = "changed"
	second := server.cachedPXFStatus(context.Background())
	require.NotNil(t, second)
	assert.Equal(t, "UNREACHABLE", second.Status)
}
