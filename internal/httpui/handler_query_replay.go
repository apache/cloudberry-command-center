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
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/apache/cloudberry-command-center/internal/storage"
)

// Replay cell modes. Every frame always carries its totals; these modes only
// decide which frames also carry their slice x segment cells.
const (
	replayCellsLatest   = "latest"   // default: cells for the newest frame
	replayCellsAll      = "all"      // cells for every frame (can be large)
	replayCellsNone     = "none"     // totals only
	replayCellsSelected = "selected" // cells for the frame picked by frame= or at=
)

type queryReplayOptions struct {
	cells     string
	frame     int // index into the full frame list; -1 when unset
	at        time.Time
	maxFrames int // 0 = no downsampling
}

// parseQueryReplayOptions reads the optional query parameters:
//
//	cells=latest|all|none  which frames carry cells (default latest)
//	frame=<index>          cells only for this frame (0 = oldest)
//	at=<RFC3339 time>      cells only for the frame with this time
//	maxFrames=<n>          keep at most n frames, evenly spaced, always
//	                       including the first, last and selected frame
func parseQueryReplayOptions(r *http.Request) (queryReplayOptions, error) {
	values := r.URL.Query()
	opts := queryReplayOptions{cells: replayCellsLatest, frame: -1}
	if raw := strings.TrimSpace(values.Get("cells")); raw != "" {
		switch raw {
		case replayCellsLatest, replayCellsAll, replayCellsNone:
			opts.cells = raw
		default:
			return opts, fmt.Errorf("cells must be one of latest, all, none")
		}
	}
	if raw := strings.TrimSpace(values.Get("frame")); raw != "" {
		index, err := strconv.Atoi(raw)
		if err != nil || index < 0 {
			return opts, fmt.Errorf("frame must be a non-negative integer")
		}
		opts.frame = index
		opts.cells = replayCellsSelected
	}
	if raw := strings.TrimSpace(values.Get("at")); raw != "" {
		at, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			return opts, fmt.Errorf("at must be an RFC3339 time")
		}
		opts.at = at
		opts.cells = replayCellsSelected
	}
	if raw := strings.TrimSpace(values.Get("maxFrames")); raw != "" {
		maxFrames, err := strconv.Atoi(raw)
		if err != nil || maxFrames < 2 {
			return opts, fmt.Errorf("maxFrames must be an integer of at least 2")
		}
		opts.maxFrames = maxFrames
	}
	return opts, nil
}

func selectedReplayFrame(frames []*storage.QueryRuntimeReplayFrame, opts queryReplayOptions) int {
	switch {
	case opts.cells == replayCellsLatest:
		return len(frames) - 1
	case opts.cells != replayCellsSelected:
		return -1
	case !opts.at.IsZero():
		for i, frame := range frames {
			if frame.Time.Equal(opts.at) {
				return i
			}
		}
		return -1
	case opts.frame >= 0 && opts.frame < len(frames):
		return opts.frame
	}
	return -1
}

// downsampleReplayIndexes returns up to maxFrames evenly spaced indexes in
// [0, total), always including the first, the last and keep (if >= 0).
func downsampleReplayIndexes(total, maxFrames, keep int) []int {
	indexes := make([]int, 0, total)
	if maxFrames <= 0 || total <= maxFrames {
		for i := 0; i < total; i++ {
			indexes = append(indexes, i)
		}
		return indexes
	}
	seen := make(map[int]struct{}, maxFrames+1)
	add := func(i int) {
		if _, ok := seen[i]; !ok {
			seen[i] = struct{}{}
			indexes = append(indexes, i)
		}
	}
	for i := 0; i < maxFrames; i++ {
		add(i * (total - 1) / (maxFrames - 1))
	}
	if keep >= 0 && keep < total {
		add(keep)
	}
	sort.Ints(indexes)
	return indexes
}

func buildQueryReplayResponse(replay *storage.QueryRuntimeReplay, ssid, ccnt int32, opts queryReplayOptions) map[string]interface{} {
	if replay == nil {
		replay = &storage.QueryRuntimeReplay{}
	}
	selected := selectedReplayFrame(replay.Frames, opts)
	indexes := downsampleReplayIndexes(len(replay.Frames), opts.maxFrames, selected)

	frames := make([]map[string]interface{}, 0, len(indexes))
	for _, index := range indexes {
		frame := replay.Frames[index]
		withCells := opts.cells == replayCellsAll || index == selected
		cells := make([]map[string]interface{}, 0)
		if withCells {
			cells = make([]map[string]interface{}, 0, len(frame.Cells))
			for _, cell := range frame.Cells {
				cells = append(cells, map[string]interface{}{
					"sliceId":        cell.SliceID,
					"segindex":       cell.Segindex,
					"runtimeMetrics": convertRuntimeMetrics(cell.RuntimeMetrics),
				})
			}
		}
		frames = append(frames, map[string]interface{}{
			"index":       index,
			"time":        frame.Time,
			"cells":       cells,
			"hasCells":    withCells && frame.Detailed,
			"detailed":    frame.Detailed,
			"dataQuality": convertDataQuality(frame.DataQuality),
			"total": map[string]interface{}{
				"cpuTicks":   frame.Total.CPUTicks,
				"rssBytes":   frame.Total.RSSBytes,
				"spillBytes": frame.Total.SpillBytes,
				"readBytes":  frame.Total.ReadBytes,
				"writeBytes": frame.Total.WriteBytes,
				"cellCount":  frame.Total.CellCount,
			},
		})
	}

	response := map[string]interface{}{
		"available":   len(frames) > 0,
		"queryKey":    map[string]interface{}{"ssid": ssid, "ccnt": ccnt},
		"frames":      frames,
		"totalFrames": len(replay.Frames),
		"cellsMode":   opts.cells,
		"sliceIds":    nonNilInt64s(replay.SliceIDs),
		"segindexes":  nonNilInt32s(replay.Segindexes),
	}
	if len(frames) > 0 {
		response["firstSample"] = replay.FirstSample
		response["lastSample"] = replay.LastSample
	} else {
		response["message"] = "No retained procfs snapshots were found for this query. Replay covers the in-memory procfs window only."
	}
	return response
}

func nonNilInt64s(values []int64) []int64 {
	if values == nil {
		return []int64{}
	}
	return values
}

func nonNilInt32s(values []int32) []int32 {
	if values == nil {
		return []int32{}
	}
	return values
}
