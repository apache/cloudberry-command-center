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
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	pbc "github.com/apache/cloudberry-command-center/api/proto/common"
)

func trendTestProc(segment int64, pid int64, utime int64, rss int64, read int64, write int64, spill int64) *pbc.GpPidProcInfo {
	return &pbc.GpPidProcInfo{
		GpSegmentId: segment, SessId: 100, Pid: pid, Ccnt: 7, SliceId: 1, State: "SELECT",
		ProcStat:   &pbc.ProcStat{Utime: utime},
		ProcStatus: &pbc.ProcStatus{VmRss: rss},
		ProcIo:     &pbc.ProcIO{ReadBytes: read, WriteBytes: write},
		ProcSpill:  &pbc.ProcSpill{Size: spill},
	}
}

func TestGetMetricsTrend(t *testing.T) {
	SegmentConfigLock.Lock()
	oldMap := SegmentMap
	SegmentMap = make(map[SegmentKey]*SegmentConfig)
	SegmentConfigLock.Unlock()
	defer func() {
		SegmentConfigLock.Lock()
		SegmentMap = oldMap
		SegmentConfigLock.Unlock()
	}()
	SetHostnameForSegindex(0, "trend-a")
	SetHostnameForSegindex(1, "trend-b")

	ps := NewProcfsStorage()
	base := time.Now().Add(-2 * time.Minute).Truncate(time.Second)
	ps.RegisterProcfsStatWithHostStat(base, []*pbc.GpPidProcInfo{
		trendTestProc(0, 10, 0, 100, 0, 0, 0),
		trendTestProc(1, 11, 0, 200, 0, 0, 0),
	}, HostStatMap{
		"trend-a": {LoadAvg: &HostLoadAvg{Avg5: 1.1}, CPUUsage: 0.4, MemoryTotalBytes: 1000},
		"trend-b": {LoadAvg: &HostLoadAvg{Avg5: 2.2}, CPUUsage: 0.6, MemoryTotalBytes: 2000},
	}, 2, 2)
	ps.RegisterProcfsStatWithHostStat(base.Add(time.Minute), []*pbc.GpPidProcInfo{
		trendTestProc(0, 10, 20, 100, 100, 10, 1000),
		trendTestProc(1, 11, 40, 200, 400, 40, 4000),
	}, HostStatMap{
		"trend-a": {LoadAvg: &HostLoadAvg{Avg5: 2.2}, CPUUsage: 0.9, MemoryTotalBytes: 1000},
		"trend-b": {LoadAvg: &HostLoadAvg{Avg5: 3.3}, CPUUsage: 0.6, MemoryTotalBytes: 2000},
	}, 2, 2)

	report, err := ps.GetMetricsTrend(base, base.Add(time.Minute))
	require.NoError(t, err)
	require.Len(t, report.Frames, 2)
	assert.Equal(t, []string{"trend-a", "trend-b"}, report.HostNames)
	frame := report.Frames[1]
	assert.Equal(t, 0.75, frame.Cluster.CPUUsageAvg)
	assert.Equal(t, 0.9, frame.Cluster.CPUUsageMax)
	assert.Equal(t, uint64(300), frame.Cluster.MemoryUsedBytes)
	assert.Equal(t, uint64(3000), frame.Cluster.MemoryTotalBytes)
	assert.Equal(t, 1, frame.Cluster.ActiveQueries)
	assert.Equal(t, int64(5000), frame.Cluster.SpillBytes)
	assert.Equal(t, int64(500), frame.Cluster.DiskReadBytes)
	assert.Equal(t, int64(50), frame.Cluster.DiskWriteBytes)
	require.Len(t, frame.Hosts, 2)
	assert.Equal(t, "trend-a", frame.Hosts[0].HostName)
	assert.Equal(t, uint64(1000), frame.Hosts[0].MemoryTotalBytes)
	assert.Equal(t, int64(100), frame.Hosts[0].DiskReadBytes)
	assert.Equal(t, int64(4000), frame.Hosts[1].SpillBytes)

	filtered, err := ps.GetMetricsTrend(base.Add(30*time.Second), base.Add(2*time.Minute))
	require.NoError(t, err)
	require.Len(t, filtered.Frames, 1)
	assert.Equal(t, base.Add(time.Minute), filtered.Frames[0].Time)

	latest, err := ps.GetLatestMetricsFrame()
	require.NoError(t, err)
	require.NotNil(t, latest)
	assert.Equal(t, frame, latest)
}

func TestGetLatestMetricsFrameEmpty(t *testing.T) {
	latest, err := NewProcfsStorage().GetLatestMetricsFrame()
	require.NoError(t, err)
	assert.Nil(t, latest)
}

func TestProcfsSubscription(t *testing.T) {
	ps := NewProcfsStorage()
	updates, cancel := ps.SubscribeUpdates()
	base := time.Now().Truncate(time.Second)
	ps.RegisterProcfsStat(base, nil)
	select {
	case stamp := <-updates:
		assert.Equal(t, base, stamp)
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for procfs update")
	}
	cancel()
	_, ok := <-updates
	assert.False(t, ok)
}

func TestWithRetentionWindow(t *testing.T) {
	ps := NewProcfsStorage(WithRetentionWindow(30*time.Minute, 15*time.Second))
	assert.Equal(t, 121, ps.maximumStoredPoints)
	ps = NewProcfsStorage(WithRetentionWindow(30*time.Minute, time.Minute))
	assert.Equal(t, 31, ps.maximumStoredPoints)
	ps = NewProcfsStorage(WithRetentionWindow(0, 15*time.Second))
	assert.Equal(t, defaultStoredPoints, ps.maximumStoredPoints)
}
