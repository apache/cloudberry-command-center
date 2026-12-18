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
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/apache/cloudberry-command-center/internal/storage"
)

const osAdvisorDocsURL = "https://cloudberry.apache.org/docs/deployment/prepare-to-deploy/"

type HostConfigAdvisorReport struct {
	GeneratedAt   time.Time                  `json:"generatedAt"`
	Summary       ConfigAdvisorSummary       `json:"summary"`
	Checks        []ConfigAdvisorCheck       `json:"checks"`
	MatrixColumns []ConfigMatrixColumn       `json:"matrixColumns"`
	MatrixRows    []ConfigMatrixRow          `json:"matrixRows"`
	MemoryBasis   []ConfigAdvisorMemoryBasis `json:"memoryBasis"`
	HostCount     int                        `json:"hostCount"`
}

type osAdvisorHost struct {
	Hostname         string
	Values           map[string]string
	MemoryTotalBytes uint64
	SwapTotalBytes   uint64
	PrimaryIDs       []int
	MirrorCount      int
	DataDirs         []string
}

type osSegmentRow struct {
	Content  int    `db:"content"`
	Hostname string `db:"hostname"`
	Role     string `db:"role"`
	Port     int    `db:"port"`
	DataDir  string `db:"data_dir"`
}

var osMatrixSettings = []struct {
	Name  string
	Label string
}{
	{"kernel.shmall", "shmall"},
	{"kernel.shmmax", "shmmax"},
	{"kernel.shmmni", "shmmni"},
	{"vm.overcommit_memory", "overcommit memory"},
	{"vm.overcommit_ratio", "overcommit ratio"},
	{"vm.min_free_kbytes", "min free kB"},
	{"vm.dirty_ratio", "dirty ratio"},
	{"vm.dirty_background_ratio", "dirty bg ratio"},
	{"net.ipv4.ip_local_port_range", "local port range"},
	{"net.ipv4.ipfrag_high_thresh", "ipfrag high"},
	{"net.ipv4.ipfrag_low_thresh", "ipfrag low"},
	{"net.ipv4.ipfrag_time", "ipfrag time"},
	{"transparent_hugepage.enabled", "THP"},
	{"limits.nofile.soft", "nofile soft"},
	{"limits.nofile.hard", "nofile hard"},
	{"limits.nproc.hard", "nproc hard"},
	{"limits.core.soft", "core soft"},
	{"data_disk.scheduler", "data disk scheduler"},
	{"data_disk.read_ahead_kb", "data disk readahead"},
}

const osSegmentsQ = `
SELECT content,
       COALESCE(hostname, '') AS hostname,
       role::text AS role,
       port,
       COALESCE(datadir, '') AS data_dir
FROM gp_segment_configuration
ORDER BY content, role`

func GetHostConfigAdvisorReport(ctx context.Context, osInfos []*storage.HostOSInfo, hostMemory []*storage.HostMemoryInfo) (*HostConfigAdvisorReport, error) {
	currentDB, err := currentGPConnection()
	if err != nil {
		return nil, err
	}
	segmentRows := make([]osSegmentRow, 0)
	if err := queryOnDB(ctx, currentDB, osSegmentsQ, &segmentRows); err != nil {
		return nil, fmt.Errorf("query segment configuration for OS advisor: %w", err)
	}

	byHost := make(map[string]*osAdvisorHost)
	for _, info := range osInfos {
		if info == nil {
			continue
		}
		byHost[info.Hostname] = &osAdvisorHost{
			Hostname: info.Hostname,
			Values:   info.Values,
		}
	}
	for _, memory := range hostMemory {
		if memory == nil {
			continue
		}
		if host, ok := byHost[memory.Hostname]; ok {
			host.MemoryTotalBytes = memory.MemoryTotalBytes
			host.SwapTotalBytes = memory.SwapTotalBytes
		}
	}

	configuredPorts := make(map[int]struct{})
	for _, row := range segmentRows {
		if row.Port > 0 {
			configuredPorts[row.Port] = struct{}{}
		}
		host, ok := byHost[row.Hostname]
		if !ok {
			continue
		}
		if row.Role == "p" && row.Content >= 0 {
			host.PrimaryIDs = append(host.PrimaryIDs, row.Content)
		}
		if row.Role == "m" {
			host.MirrorCount++
		}
		if row.DataDir != "" {
			host.DataDirs = append(host.DataDirs, row.DataDir)
		}
	}
	ports := make([]int, 0, len(configuredPorts))
	for port := range configuredPorts {
		ports = append(ports, port)
	}
	sort.Ints(ports)

	hostnames := make([]string, 0, len(byHost))
	for hostname := range byHost {
		hostnames = append(hostnames, hostname)
	}
	sort.Strings(hostnames)
	hosts := make([]*osAdvisorHost, 0, len(hostnames))
	for _, hostname := range hostnames {
		host := byHost[hostname]
		sort.Ints(host.PrimaryIDs)
		host.DataDirs = uniqueStrings(host.DataDirs)
		hosts = append(hosts, host)
	}

	report := &HostConfigAdvisorReport{
		GeneratedAt:   time.Now(),
		HostCount:     len(hosts),
		Checks:        make([]ConfigAdvisorCheck, 0),
		MatrixColumns: make([]ConfigMatrixColumn, 0, len(osMatrixSettings)),
		MatrixRows:    make([]ConfigMatrixRow, 0, len(hosts)),
		MemoryBasis:   make([]ConfigAdvisorMemoryBasis, 0),
	}
	for _, setting := range osMatrixSettings {
		report.MatrixColumns = append(report.MatrixColumns, ConfigMatrixColumn{
			Name: setting.Name, Label: setting.Label, Unit: "",
		})
	}
	for _, host := range hosts {
		row := ConfigMatrixRow{
			Host: host.Hostname, Role: "segment", SegmentIDs: host.PrimaryIDs,
			Values: make(map[string]string, len(osMatrixSettings)),
		}
		if len(host.PrimaryIDs) == 0 {
			row.Role = "coordinator"
		}
		for _, setting := range osMatrixSettings {
			value := osMatrixSettingValue(host, setting.Name)
			if value == "" {
				value = "—"
			}
			row.Values[setting.Name] = value
		}
		report.MatrixRows = append(report.MatrixRows, row)
		if host.MemoryTotalBytes > 0 && len(host.PrimaryIDs) > 0 {
			maxActing := len(host.PrimaryIDs) + host.MirrorCount
			report.MemoryBasis = append(report.MemoryBasis, calculateMemoryBasis(
				host.Hostname, host.MemoryTotalBytes, host.SwapTotalBytes,
				len(host.PrimaryIDs), host.MirrorCount, maxActing,
			))
		}
	}

	report.Checks = append(report.Checks,
		osSharedMemoryCheck(hosts),
		osOvercommitCheck(hosts),
		osMinFreeCheck(hosts),
		osDirtyPageCheck(hosts),
		osPortRangeCheck(hosts, ports),
		osIPFragCheck(hosts),
		osSocketBufferCheck(hosts),
		osProcessLimitCheck(hosts, "nofile", 524288, 524288, false),
		osProcessLimitCheck(hosts, "nproc", 131072, 131072, false),
		osProcessLimitCheck(hosts, "core", -1, -1, true),
		osTHPCheck(hosts),
		osSELinuxCheck(hosts),
		osRemoveIPCCheck(hosts),
		osSSHDCheck(hosts),
		osNTPCheck(hosts),
		osFilesystemCheck(hosts),
		osReadAheadCheck(hosts),
		osSchedulerCheck(hosts),
		osHostConsistencyCheck(hosts),
	)
	sort.SliceStable(report.Checks, func(i, j int) bool {
		left, right := report.Checks[i], report.Checks[j]
		if severityOrder(left.Severity) != severityOrder(right.Severity) {
			return severityOrder(left.Severity) < severityOrder(right.Severity)
		}
		return left.ID < right.ID
	})
	for _, check := range report.Checks {
		report.Summary.Total++
		switch check.Severity {
		case "ok":
			report.Summary.OK++
		case "info":
			report.Summary.Info++
		case "warning":
			report.Summary.Warning++
		case "critical":
			report.Summary.Critical++
		default:
			report.Summary.Unknown++
		}
	}
	return report, nil
}

func osMatrixSettingValue(host *osAdvisorHost, name string) string {
	switch name {
	case "data_disk.scheduler", "data_disk.read_ahead_kb":
		mounts := hostDataMounts(host)
		if len(mounts) == 0 {
			return ""
		}
		suffix := ".scheduler"
		if name == "data_disk.read_ahead_kb" {
			suffix = ".read_ahead_kb"
		}
		return host.Values["disk."+mounts[0]+suffix]
	default:
		return host.Values[name]
	}
}

func osText(host *osAdvisorHost, key string) string {
	if value := host.Values[key]; value != "" {
		return value
	}
	return "—"
}

func osInt(host *osAdvisorHost, key string) (int64, bool) {
	value, ok := host.Values[key]
	if !ok {
		return 0, false
	}
	parsed, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil {
		return 0, false
	}
	return parsed, true
}

func osUint(host *osAdvisorHost, key string) (uint64, bool) {
	value, ok := host.Values[key]
	if !ok {
		return 0, false
	}
	parsed, err := strconv.ParseUint(strings.TrimSpace(value), 10, 64)
	if err != nil {
		return 0, false
	}
	return parsed, true
}

func osSeverityFromCounts(failed, unknown, total int) string {
	if total == 0 || unknown == total {
		return "unknown"
	}
	if failed > 0 {
		return "warning"
	}
	if unknown > 0 {
		return "unknown"
	}
	return "ok"
}

func osHostDetails(hosts []*osAdvisorHost, fn func(*osAdvisorHost) string) []ConfigAdvisorDetail {
	result := make([]ConfigAdvisorDetail, 0, len(hosts))
	for _, host := range hosts {
		result = append(result, ConfigAdvisorDetail{Label: host.Hostname, Value: fn(host)})
	}
	return result
}

func osSharedMemoryCheck(hosts []*osAdvisorHost) ConfigAdvisorCheck {
	failed, unknown := 0, 0
	details := make([]ConfigAdvisorDetail, 0, len(hosts))
	var firstTargetable *osAdvisorHost
	var firstShmall, firstShmmax uint64
	for _, host := range hosts {
		pageSize, okPage := osUint(host, "page_size")
		shmall, okSmall := osUint(host, "kernel.shmall")
		shmmax, okMax := osUint(host, "kernel.shmmax")
		shmmni, okMni := osInt(host, "kernel.shmmni")
		if host.MemoryTotalBytes == 0 || !okPage || pageSize == 0 {
			unknown++
			details = append(details, ConfigAdvisorDetail{Label: host.Hostname, Value: "RAM/page size unavailable"})
			continue
		}
		physPages := host.MemoryTotalBytes / pageSize
		targetShmall := physPages / 2
		targetShmmax := targetShmall * pageSize
		ok := okSmall && shmall >= targetShmall && okMax && shmmax >= targetShmmax && okMni && shmmni >= 4096
		if !ok {
			failed++
		}
		if firstTargetable == nil {
			firstTargetable = host
			firstShmall, firstShmmax = targetShmall, targetShmmax
		}
		details = append(details, ConfigAdvisorDetail{
			Label: host.Hostname,
			Value: fmt.Sprintf("shmall=%s (target ≥ %d), shmmax=%s (target ≥ %d), shmmni=%s",
				osText(host, "kernel.shmall"), targetShmall, osText(host, "kernel.shmmax"), targetShmmax, osText(host, "kernel.shmmni")),
		})
	}
	check := ConfigAdvisorCheck{
		ID: "os.shared_memory", Setting: "kernel.shmall, kernel.shmmax, kernel.shmmni",
		Title: "Shared memory limits", Severity: osSeverityFromCounts(failed, unknown, len(hosts)),
		Current:     fmt.Sprintf("%d/%d hosts below target", failed, len(hosts)),
		Recommended: "shmall = _PHYS_PAGES / 2; shmmax = shmall × PAGE_SIZE; shmmni = 4096",
		Reason:      "Shared memory limits are derived from each host's physical pages and page size.",
		DocURL:      osAdvisorDocsURL, Details: details,
	}
	if check.Severity == "ok" {
		check.Current = fmt.Sprintf("%d/%d hosts at or above target", len(hosts), len(hosts))
	} else if firstTargetable != nil {
		check.Fix = fmt.Sprintf("kernel.shmall = %d\nkernel.shmmax = %d\nkernel.shmmni = 4096\nsysctl -p", firstShmall, firstShmmax)
	}
	return check
}

func osOvercommitCheck(hosts []*osAdvisorHost) ConfigAdvisorCheck {
	failed, unknown := 0, 0
	details := make([]ConfigAdvisorDetail, 0, len(hosts))
	var firstFix []string
	for _, host := range hosts {
		if host.MemoryTotalBytes == 0 {
			unknown++
			continue
		}
		ramGB := float64(host.MemoryTotalBytes) / (1024 * 1024 * 1024)
		swapGB := float64(host.SwapTotalBytes) / (1024 * 1024 * 1024)
		gpVmemGB := ((swapGB + ramGB) - (7.5 + 0.05*ramGB)) / 1.7
		if ramGB >= 256 {
			gpVmemGB = ((swapGB + ramGB) - (7.5 + 0.05*ramGB)) / 1.17
		}
		if gpVmemGB < 0 {
			gpVmemGB = 0
		}
		recommendedRatio := int64(math.Round((ramGB - 0.026*gpVmemGB) / ramGB * 100))
		mode, okMode := osInt(host, "vm.overcommit_memory")
		ratio, okRatio := osInt(host, "vm.overcommit_ratio")
		ok := okMode && mode == 2 && okRatio && absInt64(ratio-recommendedRatio) <= 2
		if !ok {
			failed++
		}
		if !ok && len(firstFix) == 0 {
			firstFix = []string{fmt.Sprintf("vm.overcommit_memory = 2"), fmt.Sprintf("vm.overcommit_ratio = %d", recommendedRatio)}
		}
		details = append(details, ConfigAdvisorDetail{
			Label: host.Hostname,
			Value: fmt.Sprintf("memory=%s (target 2), ratio=%s (target ≈ %d)", osText(host, "vm.overcommit_memory"), osText(host, "vm.overcommit_ratio"), recommendedRatio),
		})
	}
	check := ConfigAdvisorCheck{
		ID: "os.overcommit", Setting: "vm.overcommit_memory, vm.overcommit_ratio",
		Title: "Virtual memory overcommit", Severity: osSeverityFromCounts(failed, unknown, len(hosts)),
		Current:     fmt.Sprintf("%d/%d hosts differ from the memory formula", failed, len(hosts)),
		Recommended: "vm.overcommit_memory = 2; vm.overcommit_ratio = round((RAM − 0.026 × gp_vmem) / RAM × 100)",
		Reason:      "Overcommit ratio is calculated from host RAM, swap and the Cloudberry memory formula.",
		DocURL:      osAdvisorDocsURL, Details: details,
	}
	if len(firstFix) > 0 {
		check.Fix = strings.Join(firstFix, "\n") + "\nsysctl -p"
	}
	return check
}

func osMinFreeCheck(hosts []*osAdvisorHost) ConfigAdvisorCheck {
	failed, unknown := 0, 0
	details := make([]ConfigAdvisorDetail, 0, len(hosts))
	var firstFix string
	for _, host := range hosts {
		if host.MemoryTotalBytes == 0 {
			unknown++
			continue
		}
		totalKB := float64(host.MemoryTotalBytes) / 1024
		low := int64(totalKB * 0.03)
		high := int64(totalKB * 0.05)
		current, ok := osInt(host, "vm.min_free_kbytes")
		if !ok || current < low || current > high {
			failed++
			if firstFix == "" {
				firstFix = fmt.Sprintf("vm.min_free_kbytes = %d", low)
			}
		}
		details = append(details, ConfigAdvisorDetail{
			Label: host.Hostname,
			Value: fmt.Sprintf("%s kB (target %d–%d kB)", osText(host, "vm.min_free_kbytes"), low, high),
		})
	}
	check := ConfigAdvisorCheck{
		ID: "os.min_free_kbytes", Setting: "vm.min_free_kbytes",
		Title: "Minimum free memory", Severity: osSeverityFromCounts(failed, unknown, len(hosts)),
		Current:     fmt.Sprintf("%d/%d hosts outside 3–5%% of RAM", failed, len(hosts)),
		Recommended: "3% of host RAM (never above 5%)",
		Reason:      "Reserve enough memory for network and storage drivers without exceeding the safe 5% ceiling.",
		DocURL:      osAdvisorDocsURL, Details: details,
	}
	if firstFix != "" {
		check.Fix = firstFix + "\nsysctl -p"
	}
	return check
}

func osDirtyPageCheck(hosts []*osAdvisorHost) ConfigAdvisorCheck {
	failed, unknown := 0, 0
	details := make([]ConfigAdvisorDetail, 0, len(hosts))
	for _, host := range hosts {
		if host.MemoryTotalBytes == 0 {
			unknown++
			continue
		}
		ramGB := float64(host.MemoryTotalBytes) / (1024 * 1024 * 1024)
		ok := false
		if ramGB <= 64 {
			bgRatio, ok1 := osInt(host, "vm.dirty_background_ratio")
			ratio, ok2 := osInt(host, "vm.dirty_ratio")
			bgBytes, ok3 := osInt(host, "vm.dirty_background_bytes")
			bytes, ok4 := osInt(host, "vm.dirty_bytes")
			ok = ok1 && ok2 && ok3 && ok4 && bgRatio == 3 && ratio == 10 && bgBytes == 0 && bytes == 0
		} else {
			bgRatio, ok1 := osInt(host, "vm.dirty_background_ratio")
			ratio, ok2 := osInt(host, "vm.dirty_ratio")
			bgBytes, ok3 := osInt(host, "vm.dirty_background_bytes")
			bytes, ok4 := osInt(host, "vm.dirty_bytes")
			ok = ok1 && ok2 && ok3 && ok4 && bgRatio == 0 && ratio == 0 && bgBytes == 1610612736 && bytes == 4294967296
		}
		if !ok {
			failed++
		}
		details = append(details, ConfigAdvisorDetail{
			Label: host.Hostname,
			Value: fmt.Sprintf("ratio %s/%s, bytes %s/%s", osText(host, "vm.dirty_background_ratio"), osText(host, "vm.dirty_ratio"), osText(host, "vm.dirty_background_bytes"), osText(host, "vm.dirty_bytes")),
		})
	}
	check := ConfigAdvisorCheck{
		ID: "os.dirty_pages", Setting: "vm.dirty_*",
		Title: "Dirty page writeback", Severity: osSeverityFromCounts(failed, unknown, len(hosts)),
		Current:     fmt.Sprintf("%d/%d hosts use the wrong profile", failed, len(hosts)),
		Recommended: "≤64GB RAM: dirty_background_ratio=3, dirty_ratio=10, byte limits=0; >64GB RAM: ratios=0, bytes 1.5GB/4GB",
		Reason:      "Cloudberry uses different dirty page profiles for hosts above and below 64GB of RAM.",
		DocURL:      osAdvisorDocsURL, Details: details,
	}
	if failed > 0 {
		check.Fix = "For hosts ≤64GB RAM: vm.dirty_background_ratio = 3; vm.dirty_ratio = 10; remove byte limits.\nThen run sysctl -p."
	}
	return check
}

func osPortRangeCheck(hosts []*osAdvisorHost, ports []int) ConfigAdvisorCheck {
	failed, unknown := 0, 0
	details := make([]ConfigAdvisorDetail, 0, len(hosts))
	for _, host := range hosts {
		fields := strings.Fields(host.Values["net.ipv4.ip_local_port_range"])
		if len(fields) != 2 {
			unknown++
			continue
		}
		low, errLow := strconv.Atoi(fields[0])
		high, errHigh := strconv.Atoi(fields[1])
		if errLow != nil || errHigh != nil {
			unknown++
			continue
		}
		conflicts := make([]string, 0)
		for _, port := range ports {
			if port >= low && port <= high {
				conflicts = append(conflicts, strconv.Itoa(port))
			}
		}
		ok := len(conflicts) == 0 && low < high
		if !ok {
			failed++
		}
		value := fmt.Sprintf("%s", strings.Join(fields, " "))
		if len(conflicts) > 0 {
			value += fmt.Sprintf(" overlaps cluster ports: %s", strings.Join(conflicts, ", "))
		}
		details = append(details, ConfigAdvisorDetail{Label: host.Hostname, Value: value})
	}
	check := ConfigAdvisorCheck{
		ID: "os.port_range", Setting: "net.ipv4.ip_local_port_range",
		Title: "Ephemeral port range", Severity: osSeverityFromCounts(failed, unknown, len(hosts)),
		Current:     fmt.Sprintf("%d/%d hosts overlap cluster ports", failed, len(hosts)),
		Recommended: "ephemeral range must not include Cloudberry segment/mirror ports",
		Reason:      "Client ephemeral ports must not collide with Cloudberry listener ports.",
		DocURL:      osAdvisorDocsURL, Details: details,
	}
	if failed > 0 {
		check.Fix = "Choose net.ipv4.ip_local_port_range values outside the cluster ports shown in the details, then run sysctl -p."
	}
	return check
}

func osIPFragCheck(hosts []*osAdvisorHost) ConfigAdvisorCheck {
	failed, unknown := 0, 0
	details := make([]ConfigAdvisorDetail, 0, len(hosts))
	for _, host := range hosts {
		high, okHigh := osInt(host, "net.ipv4.ipfrag_high_thresh")
		low, okLow := osInt(host, "net.ipv4.ipfrag_low_thresh")
		timeout, okTime := osInt(host, "net.ipv4.ipfrag_time")
		if !okHigh || !okLow || !okTime {
			unknown++
			continue
		}
		ok := high >= 41943040 && low >= 31457280 && timeout >= 60 && low < high
		if !ok {
			failed++
		}
		details = append(details, ConfigAdvisorDetail{
			Label: host.Hostname,
			Value: fmt.Sprintf("high=%d low=%d time=%d", high, low, timeout),
		})
	}
	check := ConfigAdvisorCheck{
		ID: "os.ipfrag", Setting: "net.ipv4.ipfrag_*",
		Title: "IP fragment reassembly buffers", Severity: osSeverityFromCounts(failed, unknown, len(hosts)),
		Current:     fmt.Sprintf("%d/%d hosts below baseline", failed, len(hosts)),
		Recommended: "ipfrag_high_thresh ≥ 41943040; ipfrag_low_thresh ≥ 31457280; ipfrag_time ≥ 60",
		Reason:      "Cloudberry UDP interconnect needs IP fragment buffers; consider 512MB high threshold if interconnect errors appear.",
		DocURL:      osAdvisorDocsURL, Details: details,
	}
	if failed > 0 {
		check.Fix = "net.ipv4.ipfrag_high_thresh = 41943040\nnet.ipv4.ipfrag_low_thresh = 31457280\nnet.ipv4.ipfrag_time = 60\nsysctl -p"
	}
	return check
}

func osSocketBufferCheck(hosts []*osAdvisorHost) ConfigAdvisorCheck {
	failed, unknown := 0, 0
	details := make([]ConfigAdvisorDetail, 0, len(hosts))
	for _, host := range hosts {
		rmem, okR := osInt(host, "net.core.rmem_max")
		wmem, okW := osInt(host, "net.core.wmem_max")
		if !okR || !okW {
			unknown++
			continue
		}
		ok := rmem >= 2097152 && wmem >= 2097152
		if !ok {
			failed++
		}
		details = append(details, ConfigAdvisorDetail{Label: host.Hostname, Value: fmt.Sprintf("rmem_max=%d wmem_max=%d", rmem, wmem)})
	}
	check := ConfigAdvisorCheck{
		ID: "os.socket_buffers", Setting: "net.core.rmem_max, net.core.wmem_max",
		Title: "Network socket buffer limits", Severity: osSeverityFromCounts(failed, unknown, len(hosts)),
		Current:     fmt.Sprintf("%d/%d hosts below 2 MB", failed, len(hosts)),
		Recommended: "net.core.rmem_max = 2097152; net.core.wmem_max = 2097152",
		Reason:      "Larger socket buffers support Cloudberry interconnect traffic.",
		DocURL:      osAdvisorDocsURL, Details: details,
	}
	if failed > 0 {
		check.Fix = "net.core.rmem_max = 2097152\nnet.core.wmem_max = 2097152\nsysctl -p"
	}
	return check
}

func osProcessLimitCheck(hosts []*osAdvisorHost, name string, softTarget, hardTarget int64, unlimitedTarget bool) ConfigAdvisorCheck {
	failed, unknown := 0, 0
	details := make([]ConfigAdvisorDetail, 0, len(hosts))
	for _, host := range hosts {
		softText := host.Values["limits."+name+".soft"]
		hardText := host.Values["limits."+name+".hard"]
		if softText == "" || hardText == "" {
			unknown++
			continue
		}
		softOK := limitMeets(softText, softTarget, unlimitedTarget)
		hardOK := limitMeets(hardText, hardTarget, unlimitedTarget)
		if !softOK || !hardOK {
			failed++
		}
		details = append(details, ConfigAdvisorDetail{Label: host.Hostname, Value: fmt.Sprintf("soft=%s hard=%s", softText, hardText)})
	}
	title := "Process limit: " + name
	recommended := fmt.Sprintf("soft ≥ %d; hard ≥ %d", softTarget, hardTarget)
	if unlimitedTarget {
		recommended = "soft = unlimited; hard = unlimited"
	}
	check := ConfigAdvisorCheck{
		ID: "os.limit." + name, Setting: "process limit " + name,
		Title: title, Severity: osSeverityFromCounts(failed, unknown, len(hosts)),
		Current:     fmt.Sprintf("%d/%d hosts below target", failed, len(hosts)),
		Recommended: recommended,
		Reason:      "Values are read from /proc/<postgres-pid>/limits so PAM overrides are included.",
		DocURL:      osAdvisorDocsURL, Details: details,
	}
	if failed > 0 {
		if unlimitedTarget {
			check.Fix = fmt.Sprintf("* soft %s unlimited\n* hard %s unlimited", name, name)
		} else {
			check.Fix = fmt.Sprintf("* soft %s %d\n* hard %s %d", name, softTarget, name, hardTarget)
		}
	}
	return check
}

func limitMeets(text string, target int64, unlimitedTarget bool) bool {
	if text == "unlimited" {
		return true
	}
	value, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return false
	}
	if unlimitedTarget {
		return value < 0
	}
	return value >= target
}

func osTHPCheck(hosts []*osAdvisorHost) ConfigAdvisorCheck {
	failed, unknown := 0, 0
	details := make([]ConfigAdvisorDetail, 0, len(hosts))
	for _, host := range hosts {
		value := host.Values["transparent_hugepage.enabled"]
		if value == "" {
			unknown++
			continue
		}
		if value != "never" {
			failed++
		}
		details = append(details, ConfigAdvisorDetail{Label: host.Hostname, Value: value})
	}
	check := ConfigAdvisorCheck{
		ID: "os.thp", Setting: "transparent_hugepage.enabled",
		Title: "Transparent Huge Pages", Severity: osSeverityFromCounts(failed, unknown, len(hosts)),
		Current:     fmt.Sprintf("%d/%d hosts have THP enabled", failed, len(hosts)),
		Recommended: "never",
		Reason:      "THP degrades Cloudberry performance and should be deactivated.",
		DocURL:      osAdvisorDocsURL, Details: details,
	}
	if failed > 0 {
		check.Fix = "grubby --update-kernel=ALL --args=\"transparent_hugepage=never\""
	}
	return check
}

func osSELinuxCheck(hosts []*osAdvisorHost) ConfigAdvisorCheck {
	failed, unknown := 0, 0
	details := make([]ConfigAdvisorDetail, 0, len(hosts))
	for _, host := range hosts {
		value := host.Values["selinux"]
		if value == "" {
			unknown++
			continue
		}
		if value == "enforcing" {
			failed++
		}
		details = append(details, ConfigAdvisorDetail{Label: host.Hostname, Value: value})
	}
	check := ConfigAdvisorCheck{
		ID: "os.selinux", Setting: "SELinux",
		Title: "SELinux mode", Severity: osSeverityFromCounts(failed, unknown, len(hosts)),
		Current:     fmt.Sprintf("%d/%d hosts enforcing", failed, len(hosts)),
		Recommended: "disabled or permissive; enforcing requires tested unconfined access",
		Reason:      "Cloudberry requires SELinux disabled, permissive, or explicitly configured for unconfined access.",
		DocURL:      osAdvisorDocsURL, Details: details,
	}
	if failed > 0 {
		check.Fix = "Set SELINUX=disabled in /etc/selinux/config, then reboot."
	}
	return check
}

func osRemoveIPCCheck(hosts []*osAdvisorHost) ConfigAdvisorCheck {
	failed, unknown := 0, 0
	details := make([]ConfigAdvisorDetail, 0, len(hosts))
	for _, host := range hosts {
		value := host.Values["removeipc"]
		if value == "" {
			unknown++
			continue
		}
		if value != "no" {
			failed++
		}
		details = append(details, ConfigAdvisorDetail{Label: host.Hostname, Value: value})
	}
	check := ConfigAdvisorCheck{
		ID: "os.removeipc", Setting: "RemoveIPC",
		Title: "systemd RemoveIPC", Severity: osSeverityFromCounts(failed, unknown, len(hosts)),
		Current:     fmt.Sprintf("%d/%d hosts RemoveIPC=yes", failed, len(hosts)),
		Recommended: "RemoveIPC=no",
		Reason:      "RemoveIPC=yes can remove Cloudberry IPC objects at logout and break gpinitsystem.",
		DocURL:      osAdvisorDocsURL, Details: details,
	}
	if failed > 0 {
		check.Fix = "Edit /etc/systemd/logind.conf: RemoveIPC=no\nThen restart systemd-logind or reboot."
	}
	return check
}

func osSSHDCheck(hosts []*osAdvisorHost) ConfigAdvisorCheck {
	failed, unknown := 0, 0
	details := make([]ConfigAdvisorDetail, 0, len(hosts))
	for _, host := range hosts {
		startups := host.Values["sshd.maxstartups"]
		sessions := host.Values["sshd.maxsessions"]
		if startups == "" || sessions == "" {
			unknown++
			continue
		}
		if maxStartupsValue(startups) < 200 || maxSessionsValue(sessions) < 200 {
			failed++
		}
		details = append(details, ConfigAdvisorDetail{Label: host.Hostname, Value: fmt.Sprintf("MaxStartups=%s MaxSessions=%s", startups, sessions)})
	}
	check := ConfigAdvisorCheck{
		ID: "os.sshd", Setting: "sshd MaxStartups/MaxSessions",
		Title: "SSH connection thresholds", Severity: osSeverityFromCounts(failed, unknown, len(hosts)),
		Current:     fmt.Sprintf("%d/%d hosts below recommended thresholds", failed, len(hosts)),
		Recommended: "MaxStartups ≥ 200; MaxSessions ≥ 200",
		Reason:      "Large or cloud deployments need enough SSH concurrency for Cloudberry management utilities.",
		DocURL:      osAdvisorDocsURL, Details: details,
	}
	if failed > 0 {
		check.Fix = "sshd_config:\nMaxStartups 200\nMaxSessions 200\nThen restart sshd."
	}
	return check
}

func maxStartupsValue(value string) int {
	last := value
	if strings.Contains(value, ":") {
		parts := strings.Split(value, ":")
		last = parts[len(parts)-1]
	}
	parsed, err := strconv.Atoi(last)
	if err != nil {
		return 0
	}
	return parsed
}

func maxSessionsValue(value string) int {
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0
	}
	return parsed
}

func osNTPCheck(hosts []*osAdvisorHost) ConfigAdvisorCheck {
	okCount, unknown := 0, 0
	for _, host := range hosts {
		switch host.Values["ntp.synchronized"] {
		case "true":
			okCount++
		default:
			unknown++
		}
	}
	if unknown == len(hosts) {
		return ConfigAdvisorCheck{
			ID: "os.ntp", Setting: "NTP synchronization",
			Title: "Clock synchronization", Severity: "unknown",
			Current:     "not readable from the agent",
			Recommended: "chrony/ntpd or systemd-timesyncd active and synchronized",
			Reason:      "The agent could not determine NTP sync state from the files available in this container.",
			DocURL:      osAdvisorDocsURL,
		}
	}
	severity := "ok"
	if unknown > 0 {
		severity = "unknown"
	}
	return ConfigAdvisorCheck{
		ID: "os.ntp", Setting: "NTP synchronization",
		Title: "Clock synchronization", Severity: severity,
		Current:     fmt.Sprintf("%d/%d hosts report synchronized", okCount, len(hosts)),
		Recommended: "chrony/ntpd or systemd-timesyncd active and synchronized",
		Reason:      "NTP keeps cluster clocks accurate for data integrity.",
		DocURL:      osAdvisorDocsURL,
	}
}

func osFilesystemCheck(hosts []*osAdvisorHost) ConfigAdvisorCheck {
	failed, unknown := 0, 0
	details := make([]ConfigAdvisorDetail, 0, len(hosts))
	for _, host := range hosts {
		mounts := hostDataMounts(host)
		if len(mounts) == 0 {
			unknown++
			continue
		}
		hostOK := true
		values := make([]string, 0, len(mounts))
		for _, mount := range mounts {
			fs := host.Values["disk."+mount+".fs_type"]
			options := host.Values["disk."+mount+".options"]
			opts := splitOptions(options)
			ok := fs == "xfs" && opts["noatime"] && opts["inode64"]
			if !ok {
				hostOK = false
			}
			values = append(values, fmt.Sprintf("%s fs=%s options=%s", mount, fs, options))
		}
		if !hostOK {
			failed++
		}
		details = append(details, ConfigAdvisorDetail{Label: host.Hostname, Value: strings.Join(values, "; ")})
	}
	check := ConfigAdvisorCheck{
		ID: "os.filesystem", Setting: "data directory filesystem",
		Title: "Data directory filesystem", Severity: osSeverityFromCounts(failed, unknown, len(hosts)),
		Current:     fmt.Sprintf("%d/%d hosts not using xfs with noatime,inode64", failed, len(hosts)),
		Recommended: "xfs with noatime and inode64 (rw,nodev,noatime,inode64)",
		Reason:      "XFS is the recommended filesystem for Cloudberry data directories.",
		DocURL:      osAdvisorDocsURL, Details: details,
	}
	if failed > 0 {
		check.Fix = "Edit /etc/fstab to use xfs with rw,nodev,noatime,inode64, then remount or reboot."
	}
	return check
}

func hostDataMounts(host *osAdvisorHost) []string {
	mounts := make(map[string]struct{})
	for _, dataDir := range host.DataDirs {
		best := ""
		for key := range host.Values {
			if !strings.HasPrefix(key, "disk.") || !strings.HasSuffix(key, ".fs_type") {
				continue
			}
			mount := strings.TrimSuffix(strings.TrimPrefix(key, "disk."), ".fs_type")
			if dataDir == mount || strings.HasPrefix(dataDir, mount+"/") {
				if len(mount) > len(best) {
					best = mount
				}
			}
		}
		if best != "" {
			mounts[best] = struct{}{}
		}
	}
	result := make([]string, 0, len(mounts))
	for mount := range mounts {
		result = append(result, mount)
	}
	sort.Strings(result)
	return result
}

func splitOptions(options string) map[string]bool {
	result := make(map[string]bool)
	for _, option := range strings.Split(options, ",") {
		result[option] = true
	}
	return result
}

func osReadAheadCheck(hosts []*osAdvisorHost) ConfigAdvisorCheck {
	failed, unknown := 0, 0
	details := make([]ConfigAdvisorDetail, 0, len(hosts))
	for _, host := range hosts {
		mounts := hostDataMounts(host)
		if len(mounts) == 0 {
			unknown++
			continue
		}
		hostOK := true
		values := make([]string, 0, len(mounts))
		for _, mount := range mounts {
			text := host.Values["disk."+mount+".read_ahead_kb"]
			value, err := strconv.ParseInt(text, 10, 64)
			if err != nil || value != 16384 {
				hostOK = false
			}
			values = append(values, fmt.Sprintf("%s=%s kB", mount, text))
		}
		if !hostOK {
			failed++
		}
		details = append(details, ConfigAdvisorDetail{Label: host.Hostname, Value: strings.Join(values, "; ")})
	}
	check := ConfigAdvisorCheck{
		ID: "os.disk.read_ahead", Setting: "data disk read-ahead",
		Title: "Data disk read-ahead", Severity: osSeverityFromCounts(failed, unknown, len(hosts)),
		Current:     fmt.Sprintf("%d/%d hosts read-ahead != 16384 kB", failed, len(hosts)),
		Recommended: "16384 kB per data disk",
		Reason:      "Cloudberry recommends a read-ahead of 16384 for block devices containing data directories.",
		DocURL:      osAdvisorDocsURL, Details: details,
	}
	if failed > 0 {
		check.Fix = "Review the data-disk device shown in details, then run: blockdev --setra 16384 <devname>"
	}
	return check
}

func osSchedulerCheck(hosts []*osAdvisorHost) ConfigAdvisorCheck {
	failed, unknown := 0, 0
	details := make([]ConfigAdvisorDetail, 0, len(hosts))
	for _, host := range hosts {
		mounts := hostDataMounts(host)
		if len(mounts) == 0 {
			unknown++
			continue
		}
		hostOK := true
		values := make([]string, 0, len(mounts))
		for _, mount := range mounts {
			scheduler := host.Values["disk."+mount+".scheduler"]
			rotational := host.Values["disk."+mount+".rotational"]
			if scheduler == "" || rotational == "" {
				unknown++
				continue
			}
			expected := "mq-deadline"
			if rotational == "0" {
				expected = "none"
			}
			if scheduler != expected {
				hostOK = false
			}
			values = append(values, fmt.Sprintf("%s scheduler=%s rotational=%s (want %s)", mount, scheduler, rotational, expected))
		}
		if !hostOK {
			failed++
		}
		if len(values) > 0 {
			details = append(details, ConfigAdvisorDetail{Label: host.Hostname, Value: strings.Join(values, "; ")})
		}
	}
	check := ConfigAdvisorCheck{
		ID: "os.disk.scheduler", Setting: "data disk I/O scheduler",
		Title: "Data disk I/O scheduler", Severity: osSeverityFromCounts(failed, unknown, len(hosts)),
		Current:     fmt.Sprintf("%d/%d hosts use a non-recommended scheduler", failed, len(hosts)),
		Recommended: "none for NVMe/SSD (rotational=0); mq-deadline for other devices",
		Reason:      "Scheduler policy should match the storage device type.",
		DocURL:      osAdvisorDocsURL, Details: details,
	}
	if failed > 0 {
		check.Fix = "Set the scheduler from details, for example: echo mq-deadline > /sys/block/<dev>/queue/scheduler"
	}
	return check
}

func osHostConsistencyCheck(hosts []*osAdvisorHost) ConfigAdvisorCheck {
	diffs := make([]ConfigAdvisorDetail, 0)
	checked := 0
	for _, setting := range osMatrixSettings {
		values := make(map[string]struct{})
		for _, host := range hosts {
			value := osMatrixSettingValue(host, setting.Name)
			if value != "" {
				values[value] = struct{}{}
			}
		}
		if len(values) == 0 {
			continue
		}
		checked++
		if len(values) > 1 {
			_ = setting
			diffs = append(diffs, ConfigAdvisorDetail{Label: setting.Name, Value: fmt.Sprintf("%d distinct values across hosts", len(values))})
		}
	}
	severity := "ok"
	reason := "All hosts report the same values for the OS settings in the matrix."
	if len(diffs) > 0 {
		severity = "warning"
		reason = "Some OS settings differ between hosts; use the hosts × settings matrix to find the outlier."
	}
	return ConfigAdvisorCheck{
		ID: "os.host_consistency", Setting: "OS host consistency",
		Title: "OS configuration consistency", Severity: severity,
		Current:     fmt.Sprintf("%d OS settings compared across %d hosts", checked, len(hosts)),
		Recommended: "identical values on all hosts in the same role",
		Reason:      reason, DocURL: osAdvisorDocsURL, Details: diffs,
	}
}

func absInt64(value int64) int64 {
	if value < 0 {
		return -value
	}
	return value
}
