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
	"os"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"

	pb "github.com/apache/cloudberry-command-center/api/proto/agent_segment"
)

type hostMountPoint struct {
	Device     string
	MountPoint string
	FSType     string
	Options    string
}

func unescapeMountPath(value string) string {
	var b strings.Builder
	for i := 0; i < len(value); i++ {
		if value[i] == '\\' && i+3 < len(value) {
			if code, err := strconv.ParseUint(value[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(code))
				i += 3
				continue
			}
		}
		b.WriteByte(value[i])
	}
	return b.String()
}

func parseHostMounts(data string) []hostMountPoint {
	mounts := make([]hostMountPoint, 0)
	for _, line := range strings.Split(data, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		options := ""
		if len(fields) > 3 {
			options = fields[3]
		}
		mounts = append(mounts, hostMountPoint{
			Device:     unescapeMountPath(fields[0]),
			MountPoint: unescapeMountPath(fields[1]),
			FSType:     fields[2],
			Options:    options,
		})
	}
	return mounts
}

func isDiskFilesystemType(fsType string) bool {
	switch fsType {
	case "proc", "sysfs", "devpts", "mqueue", "cgroup", "cgroup2", "securityfs",
		"debugfs", "tracefs", "configfs", "fusectl", "pstore", "bpf", "autofs",
		"hugetlbfs", "rpc_pipefs", "nsfs", "devtmpfs", "tmpfs":
		return false
	default:
		return true
	}
}

// collectHostFilesystemUsage reads the agent host's mounted filesystems and
// returns capacity/usage for each real disk (excluding procfs, cgroups, tmpfs
// and other virtual filesystems). Bind mounts of the same device are
// de-duplicated: entries are sorted by mount point, so a data mount such as
// /data0 is preferred over bind-mounted config files under /etc.
func collectHostFilesystemUsage() []*pb.FilesystemUsage {
	data, err := os.ReadFile("/proc/mounts")
	if err != nil {
		return nil
	}

	mounts := parseHostMounts(string(data))
	sort.SliceStable(mounts, func(i, j int) bool {
		return mounts[i].MountPoint < mounts[j].MountPoint
	})
	seenDevices := make(map[string]bool, len(mounts))
	result := make([]*pb.FilesystemUsage, 0, len(mounts))

	for _, mount := range mounts {
		if !isDiskFilesystemType(mount.FSType) {
			continue
		}
		info, err := os.Stat(mount.MountPoint)
		if err != nil || !info.IsDir() {
			continue
		}

		var stat unix.Statfs_t
		if err := unix.Statfs(mount.MountPoint, &stat); err != nil {
			continue
		}
		blockSize := uint64(stat.Bsize)
		total := uint64(stat.Blocks) * blockSize
		if total == 0 {
			continue
		}
		deviceKey := mount.Device + "\x00" + mount.FSType
		if seenDevices[deviceKey] {
			continue
		}
		seenDevices[deviceKey] = true

		free := uint64(stat.Bfree) * blockSize
		available := uint64(stat.Bavail) * blockSize
		if free > total {
			free = total
		}
		if available > total {
			available = total
		}
		used := total - free

		result = append(result, &pb.FilesystemUsage{
			MountPoint:     mount.MountPoint,
			Device:         mount.Device,
			FsType:         mount.FSType,
			TotalBytes:     total,
			UsedBytes:      used,
			FreeBytes:      free,
			AvailableBytes: available,
			UsedPercent:    float64(used) / float64(total) * 100,
		})
	}
	return result
}
