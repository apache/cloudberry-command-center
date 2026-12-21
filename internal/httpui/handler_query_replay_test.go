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
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	pbc "github.com/apache/cloudberry-command-center/api/proto/common"
	"github.com/apache/cloudberry-command-center/internal/storage"
)

func testReplay(frames int) *storage.QueryRuntimeReplay {
	base := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	replay := &storage.QueryRuntimeReplay{SliceIDs: []int64{1}, Segindexes: []int32{0, 1}}
	for i := 0; i < frames; i++ {
		frame := &storage.QueryRuntimeReplayFrame{
			Time:     base.Add(time.Duration(i) * 15 * time.Second),
			Detailed: i >= frames-3,
			Total:    storage.QueryReplayTotal{CPUTicks: int64(i), CellCount: 2},
		}
		if frame.Detailed {
			frame.Cells = []*storage.ProcfsCellMetric{
				{QueryCellKey: storage.QueryCellKey{SliceID: 1, Segindex: 0}, RuntimeMetrics: &pbc.RuntimeMetrics{Utime: int64(i)}, HasData: true},
				{QueryCellKey: storage.QueryCellKey{SliceID: 1, Segindex: 1}, RuntimeMetrics: &pbc.RuntimeMetrics{Utime: int64(i)}, HasData: true},
			}
		}
		replay.Frames = append(replay.Frames, frame)
	}
	replay.FirstSample = replay.Frames[0].Time
	replay.LastSample = replay.Frames[frames-1].Time
	return replay
}

func replayOpts(t *testing.T, query string) queryReplayOptions {
	t.Helper()
	opts, err := parseQueryReplayOptions(httptest.NewRequest("GET", "/api/query/1/2/replay"+query, nil))
	require.NoError(t, err)
	return opts
}

func frameCells(frame map[string]interface{}) int {
	return len(frame["cells"].([]map[string]interface{}))
}

func TestQueryReplayDefaultSendsCellsForLatestFrameOnly(t *testing.T) {
	resp := buildQueryReplayResponse(testReplay(10), 1, 2, replayOpts(t, ""))
	frames := resp["frames"].([]map[string]interface{})
	require.Len(t, frames, 10)
	for i, frame := range frames[:9] {
		assert.Equal(t, 0, frameCells(frame), "frame %d", i)
		assert.Equal(t, false, frame["hasCells"])
		assert.Equal(t, int64(i), frame["total"].(map[string]interface{})["cpuTicks"])
	}
	assert.Equal(t, 2, frameCells(frames[9]))
	assert.Equal(t, true, frames[9]["hasCells"])
	assert.Equal(t, true, resp["available"])
	assert.Equal(t, 10, resp["totalFrames"])
}

func TestQueryReplaySelectsFrameByIndexOrTime(t *testing.T) {
	replay := testReplay(10)
	resp := buildQueryReplayResponse(replay, 1, 2, replayOpts(t, "?frame=8"))
	frames := resp["frames"].([]map[string]interface{})
	assert.Equal(t, 2, frameCells(frames[8]))
	assert.Equal(t, 0, frameCells(frames[9]))

	at := replay.Frames[7].Time.Format(time.RFC3339Nano)
	resp = buildQueryReplayResponse(replay, 1, 2, replayOpts(t, "?at="+at))
	frames = resp["frames"].([]map[string]interface{})
	assert.Equal(t, 2, frameCells(frames[7]))
	assert.Equal(t, true, frames[7]["hasCells"])
	assert.Equal(t, 0, frameCells(frames[9]))

	// A compact frame has no cells to send.
	resp = buildQueryReplayResponse(replay, 1, 2, replayOpts(t, "?frame=2"))
	frames = resp["frames"].([]map[string]interface{})
	assert.Equal(t, false, frames[2]["hasCells"])
	assert.Equal(t, false, frames[2]["detailed"])

	resp = buildQueryReplayResponse(replay, 1, 2, replayOpts(t, "?cells=all"))
	for _, frame := range resp["frames"].([]map[string]interface{})[7:] {
		assert.Equal(t, 2, frameCells(frame))
	}
	resp = buildQueryReplayResponse(replay, 1, 2, replayOpts(t, "?cells=none"))
	for _, frame := range resp["frames"].([]map[string]interface{}) {
		assert.Equal(t, 0, frameCells(frame))
	}
}

func TestQueryReplayDownsamplesFrames(t *testing.T) {
	resp := buildQueryReplayResponse(testReplay(121), 1, 2, replayOpts(t, "?maxFrames=5&frame=33"))
	frames := resp["frames"].([]map[string]interface{})
	indexes := make([]int, 0, len(frames))
	for _, frame := range frames {
		indexes = append(indexes, frame["index"].(int))
	}
	assert.Equal(t, []int{0, 30, 33, 60, 90, 120}, indexes)
	assert.Equal(t, 121, resp["totalFrames"])

	assert.Equal(t, []int{0, 1, 2}, downsampleReplayIndexes(3, 5, -1))
	assert.Equal(t, []int{0, 9}, downsampleReplayIndexes(10, 2, -1))
}

func TestQueryReplayRejectsBadOptions(t *testing.T) {
	for _, query := range []string{"?cells=some", "?frame=-1", "?frame=x", "?at=yesterday", "?maxFrames=1"} {
		_, err := parseQueryReplayOptions(httptest.NewRequest("GET", "/api/query/1/2/replay"+query, nil))
		assert.Error(t, err, query)
	}
}

func TestQueryReplayEmpty(t *testing.T) {
	resp := buildQueryReplayResponse(&storage.QueryRuntimeReplay{}, 1, 2, replayOpts(t, ""))
	assert.Equal(t, false, resp["available"])
	assert.NotEmpty(t, resp["message"])
	assert.Equal(t, []int64{}, resp["sliceIds"])
}
