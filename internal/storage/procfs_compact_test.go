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

package storage

import (
	"fmt"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	pbc "github.com/apache/cloudberry-command-center/api/proto/common"
)

type syntheticCluster struct {
	hosts        int
	segsPerHost  int
	slices       int
	queries      int
	osConfigKeys int
}

func withSyntheticSegmentMap(t testing.TB, cluster syntheticCluster) {
	SegmentConfigLock.Lock()
	oldMap := SegmentMap
	SegmentMap = make(map[SegmentKey]*SegmentConfig)
	SegmentConfigLock.Unlock()
	t.Cleanup(func() {
		SegmentConfigLock.Lock()
		SegmentMap = oldMap
		SegmentConfigLock.Unlock()
	})
	for h := 0; h < cluster.hosts; h++ {
		for s := 0; s < cluster.segsPerHost; s++ {
			SetHostnameForSegindex(int32(h*cluster.segsPerHost+s), fmt.Sprintf("sdw%d", h))
		}
	}
}

// procs builds one process per query, slice and segment. step makes the
// counters grow between snapshots.
func (c syntheticCluster) procs(step int64) []*pbc.GpPidProcInfo {
	segments := c.hosts * c.segsPerHost
	result := make([]*pbc.GpPidProcInfo, 0, segments*c.slices*c.queries)
	pid := int64(1000)
	for q := 0; q < c.queries; q++ {
		for sl := 1; sl <= c.slices; sl++ {
			for seg := 0; seg < segments; seg++ {
				pid++
				result = append(result, &pbc.GpPidProcInfo{
					GpSegmentId: int64(seg), SessId: int64(100 + q), Pid: pid, Ccnt: 3, SliceId: int64(sl),
					State:      "running",
					Cmdline:    fmt.Sprintf("postgres:  5432, gpadmin bench 10.0.0.1(5555) con%d seg%d cmd3 slice%d MPPEXEC SELECT", 100+q, seg, sl),
					ProcStat:   &pbc.ProcStat{Utime: 10 * step, Stime: step, Vsize: 1 << 30, Rss: 4096},
					ProcStatus: &pbc.ProcStatus{VmRss: 1000 * step, VmPeak: 2000 * step, VmSize: 1 << 30},
					ProcIo:     &pbc.ProcIO{ReadBytes: 100 * step, WriteBytes: 50 * step, Rchar: 10, Wchar: 10},
					ProcSpill:  &pbc.ProcSpill{Size: 7 * step, Files: 1},
				})
			}
		}
	}
	return result
}

func (c syntheticCluster) hostStat() HostStatMap {
	result := make(HostStatMap, c.hosts)
	for h := 0; h < c.hosts; h++ {
		osConfig := make(map[string]string, c.osConfigKeys)
		for k := 0; k < c.osConfigKeys; k++ {
			osConfig[fmt.Sprintf("disk./data%d.scheduler", k)] = "mq-deadline"
		}
		result[fmt.Sprintf("sdw%d", h)] = &HostStat{
			LoadAvg:              &HostLoadAvg{Avg5: float64(h)},
			CPUUsage:             0.5,
			MemoryTotalBytes:     64 << 30,
			MemoryAvailableBytes: 32 << 30,
			Filesystems:          []HostFilesystem{{MountPoint: "/data", FSType: "xfs", TotalBytes: 100}},
			OSConfig:             osConfig,
			PXF:                  &PXFServiceStatus{Reachable: true, PXFMetricNames: []string{"pxf.a", "pxf.b"}},
		}
	}
	return result
}

func TestProcfsCompactionKeepsTrendsAndReplay(t *testing.T) {
	cluster := syntheticCluster{hosts: 2, segsPerHost: 2, slices: 2, queries: 2, osConfigKeys: 3}
	withSyntheticSegmentMap(t, cluster)

	full := NewProcfsStorage(WithMaximumStoredPoints(10))
	compacted := NewProcfsStorage(WithMaximumStoredPoints(10), WithDetailWindow(2*time.Minute, time.Minute))
	require.Equal(t, 3, compacted.detailPoints)
	require.Equal(t, 10, full.detailPoints)

	base := time.Now().Add(-10 * time.Minute).Truncate(time.Second)
	for i := 0; i < 8; i++ {
		statTime := base.Add(time.Duration(i) * time.Minute)
		procs := cluster.procs(int64(i + 1))
		if i == 4 {
			// One query finishes and comes back idle: it must not count as active.
			procs = procs[:len(procs)/2]
		}
		full.RegisterProcfsStatWithHostStat(statTime, procs, cluster.hostStat(), 2, 2)
		compacted.RegisterProcfsStatWithHostStat(statTime, procs, cluster.hostStat(), 2, 2)
	}

	counts := compacted.retainedCounts()
	assert.Equal(t, 8, counts.snapshots)
	assert.Equal(t, 3, counts.detailedSnapshots)
	assert.Equal(t, cluster.hosts, counts.heavyHostEntries, "only the newest snapshot keeps OS config, PXF and filesystems")

	// Trends are identical: compact snapshots serve the precomputed host points.
	fullTrend, err := full.GetMetricsTrend(time.Time{}, time.Time{})
	require.NoError(t, err)
	compactTrend, err := compacted.GetMetricsTrend(time.Time{}, time.Time{})
	require.NoError(t, err)
	require.Len(t, compactTrend.Frames, len(fullTrend.Frames))
	for i := range fullTrend.Frames {
		assert.Equal(t, fullTrend.Frames[i].Cluster, compactTrend.Frames[i].Cluster, "frame %d", i)
		assert.Equal(t, fullTrend.Frames[i].Hosts, compactTrend.Frames[i].Hosts, "frame %d", i)
	}
	assert.Equal(t, 1, compactTrend.Frames[4].Cluster.ActiveQueries)
	assert.Equal(t, 2, compactTrend.Frames[0].Cluster.ActiveQueries)
	assert.Equal(t, fullTrend.HostNames, compactTrend.HostNames)

	// Replay keeps every frame; old frames carry totals only.
	key := &pbc.QueryKey{Ssid: 101, Ccnt: 3}
	fullReplay, err := full.GetQueryRuntimeReplay(key)
	require.NoError(t, err)
	compactReplay, err := compacted.GetQueryRuntimeReplay(key)
	require.NoError(t, err)
	require.Len(t, compactReplay.Frames, len(fullReplay.Frames))
	assert.Equal(t, fullReplay.SliceIDs, compactReplay.SliceIDs)
	assert.Equal(t, fullReplay.FirstSample, compactReplay.FirstSample)
	detailed := 0
	for i, frame := range compactReplay.Frames {
		assert.Equal(t, fullReplay.Frames[i].Time, frame.Time)
		assert.Equal(t, fullReplay.Frames[i].Total, frame.Total, "frame %d", i)
		assert.True(t, fullReplay.Frames[i].Detailed)
		if frame.Detailed {
			detailed++
			assert.Len(t, frame.Cells, len(fullReplay.Frames[i].Cells))
		} else {
			assert.Nil(t, frame.Cells)
		}
	}
	assert.Equal(t, 3, detailed)
	assert.Equal(t, int64(4*2*(10+1)), compactReplay.Frames[0].Total.CPUTicks)

	// A zero ccnt matches the session on both paths.
	zeroCcnt, err := compacted.GetQueryRuntimeReplay(&pbc.QueryKey{Ssid: 100})
	require.NoError(t, err)
	assert.Len(t, zeroCcnt.Frames, 8)

	// Latest-only data is still served.
	configs, err := compacted.GetHostOSConfigs()
	require.NoError(t, err)
	require.Len(t, configs, cluster.hosts)
	assert.Len(t, configs[0].Values, cluster.osConfigKeys)
	pxf, err := compacted.GetHostPXFStatuses()
	require.NoError(t, err)
	assert.Len(t, pxf, cluster.hosts)

	// The 5-minute window falls back to the oldest detailed snapshot instead
	// of diffing against a compact one.
	first, last, err := compacted.get5Min()
	require.NoError(t, err)
	assert.False(t, first.compact)
	assert.Equal(t, base.Add(5*time.Minute), first.statTime)
	assert.Equal(t, base.Add(7*time.Minute), last.statTime)
	hosts, err := compacted.GetHostsRunningQueries()
	require.NoError(t, err)
	require.Len(t, hosts, cluster.hosts)
	assert.NotNil(t, hosts[0].DataQuality)
}

func TestProcfsCompactionBoundsRetainedEntries(t *testing.T) {
	// 40 segments x 5 slices x 8 queries = 1600 process rows per snapshot.
	cluster := syntheticCluster{hosts: 5, segsPerHost: 8, slices: 5, queries: 8, osConfigKeys: 20}
	withSyntheticSegmentMap(t, cluster)
	procs := cluster.procs(1)
	perSnapshot := len(procs)

	full := NewProcfsStorage(WithRetentionWindow(30*time.Minute, 15*time.Second), WithDetailWindow(30*time.Minute, 15*time.Second))
	compacted := NewProcfsStorage(WithRetentionWindow(30*time.Minute, 15*time.Second))
	require.Equal(t, 121, compacted.maximumStoredPoints)
	require.Equal(t, 21, compacted.detailPoints)

	base := time.Now().Add(-31 * time.Minute)
	for i := 0; i < 130; i++ {
		statTime := base.Add(time.Duration(i) * 15 * time.Second)
		full.RegisterProcfsStatWithHostStat(statTime, procs, cluster.hostStat(), 5, 5)
		compacted.RegisterProcfsStatWithHostStat(statTime, procs, cluster.hostStat(), 5, 5)
	}

	fullCounts := full.retainedCounts()
	compactCounts := compacted.retainedCounts()
	t.Logf("full: %+v", fullCounts)
	t.Logf("compacted: %+v", compactCounts)

	assert.Equal(t, 121*perSnapshot, fullCounts.procRows)
	assert.Equal(t, 121, compactCounts.snapshots)
	assert.Equal(t, 21, compactCounts.detailedSnapshots)
	// Detailed rows plus one marker per active query per compact snapshot.
	assert.Equal(t, 21*perSnapshot+100*cluster.queries, compactCounts.procRows)
	assert.Less(t, compactCounts.procRows, fullCounts.procRows/5)
	assert.Equal(t, cluster.hosts, compactCounts.heavyHostEntries)
	assert.LessOrEqual(t, compactCounts.hostTrendEntries, 121*cluster.hosts)
	assert.LessOrEqual(t, compactCounts.queryTotals, 121*cluster.queries)

	trend, err := compacted.GetMetricsTrend(time.Time{}, time.Time{})
	require.NoError(t, err)
	assert.Len(t, trend.Frames, 121)
	replay, err := compacted.GetQueryRuntimeReplay(&pbc.QueryKey{Ssid: 100, Ccnt: 3})
	require.NoError(t, err)
	assert.Len(t, replay.Frames, 121)
}

func retainedHeapBytes(b *testing.B, cluster syntheticCluster, opts ...ProcfsOption) uint64 {
	b.Helper()
	ps := NewProcfsStorage(opts...)
	base := time.Now().Add(-31 * time.Minute)
	runtime.GC()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)
	for i := 0; i < 121; i++ {
		ps.RegisterProcfsStatWithHostStat(base.Add(time.Duration(i)*15*time.Second), cluster.procs(int64(i+1)), cluster.hostStat(), 1, 1)
	}
	runtime.GC()
	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	runtime.KeepAlive(ps)
	if after.HeapAlloc < before.HeapAlloc {
		return 0
	}
	return after.HeapAlloc - before.HeapAlloc
}

// BenchmarkProcfsRetainedHeap reports the heap held by a full 30-minute ring
// at a 15s refresh, with and without compaction. Run with
//
//	go test ./internal/storage -run '^$' -bench ProcfsRetainedHeap -benchtime 1x
func BenchmarkProcfsRetainedHeap(b *testing.B) {
	cluster := syntheticCluster{hosts: 25, segsPerHost: 8, slices: 5, queries: 10, osConfigKeys: 40}
	withSyntheticSegmentMap(b, cluster)
	for _, tc := range []struct {
		name string
		opts []ProcfsOption
	}{
		{"full", []ProcfsOption{WithRetentionWindow(30*time.Minute, 15*time.Second), WithDetailWindow(30*time.Minute, 15*time.Second)}},
		{"compacted", []ProcfsOption{WithRetentionWindow(30*time.Minute, 15*time.Second)}},
	} {
		b.Run(tc.name, func(b *testing.B) {
			var bytes uint64
			for i := 0; i < b.N; i++ {
				bytes = retainedHeapBytes(b, cluster, tc.opts...)
			}
			b.ReportMetric(float64(bytes)/(1<<20), "retained-MiB")
		})
	}
}
