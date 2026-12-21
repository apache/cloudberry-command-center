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
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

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

// localDiskFilesystemTypes lists filesystems backed by a local block device.
// Anything else is skipped: virtual filesystems (proc, tmpfs, cgroup...),
// read-only images that always look 100% full (squashfs, iso9660), container
// layers (overlay, aufs) and network or FUSE mounts, where statfs can block
// for a long time when the server is gone.
var localDiskFilesystemTypes = map[string]struct{}{
	"ext2": {}, "ext3": {}, "ext4": {}, "xfs": {}, "btrfs": {}, "zfs": {},
	"jfs": {}, "reiserfs": {}, "f2fs": {}, "bcachefs": {}, "nilfs2": {},
	"vfat": {}, "exfat": {},
}

func isDiskFilesystemType(fsType string) bool {
	_, ok := localDiskFilesystemTypes[fsType]
	return ok
}

// isReportedFilesystem reports whether a mount is shown as a host disk. In a
// container the root is an overlay mount that sits on the host disk; keep it,
// or a container without bind mounts would report no disk at all.
func isReportedFilesystem(fsType, mountPoint string) bool {
	return isDiskFilesystemType(fsType) || (fsType == "overlay" && mountPoint == "/")
}

// statfsTimeout bounds one statfs call. Even local filesystems can hang on a
// failing disk; a hung call must not hold up the host stat RPC.
const statfsTimeout = 2 * time.Second

// statfsInFlight remembers mount points whose statfs call has not returned
// yet, so a hung mount costs one blocked goroutine, not one per poll.
var (
	statfsInFlightMu sync.Mutex
	statfsInFlight   = make(map[string]struct{})
)

type statfsFunc func(path string, stat *unix.Statfs_t) error

// statfsWithTimeout runs statfs in a goroutine and gives up after timeout
// or when ctx ends. It returns false when the mount was skipped.
func statfsWithTimeout(ctx context.Context, path string, timeout time.Duration, statfs statfsFunc) (unix.Statfs_t, bool) {
	statfsInFlightMu.Lock()
	if _, busy := statfsInFlight[path]; busy {
		statfsInFlightMu.Unlock()
		return unix.Statfs_t{}, false
	}
	statfsInFlight[path] = struct{}{}
	statfsInFlightMu.Unlock()

	type result struct {
		stat unix.Statfs_t
		err  error
	}
	done := make(chan result, 1)
	go func() {
		var stat unix.Statfs_t
		err := statfs(path, &stat)
		statfsInFlightMu.Lock()
		delete(statfsInFlight, path)
		statfsInFlightMu.Unlock()
		done <- result{stat: stat, err: err}
	}()

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case r := <-done:
		return r.stat, r.err == nil
	case <-timer.C:
	case <-ctx.Done():
	}
	return unix.Statfs_t{}, false
}

// collectHostFilesystemUsage reads the agent host's mounted filesystems and
// returns capacity/usage for each real disk (excluding procfs, cgroups, tmpfs
// and other virtual filesystems). Bind mounts of the same device are
// de-duplicated: entries are sorted by mount point, so a data mount such as
// /data0 is preferred over bind-mounted config files under /etc.
func collectHostFilesystemUsage(ctx context.Context) []*pb.FilesystemUsage {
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
		if !isReportedFilesystem(mount.FSType, mount.MountPoint) {
			continue
		}
		if ctx.Err() != nil {
			break
		}
		// statfs on a file (a bind-mounted config file) is not a disk.
		stat, ok := statfsWithTimeout(ctx, mount.MountPoint, statfsTimeout, statfsDir)
		if !ok {
			continue
		}
		blockSize := uint64(stat.Bsize)
		total := stat.Blocks * blockSize
		if total == 0 {
			continue
		}
		deviceKey := mount.Device + "\x00" + mount.FSType
		if seenDevices[deviceKey] {
			continue
		}
		seenDevices[deviceKey] = true

		free := stat.Bfree * blockSize
		available := stat.Bavail * blockSize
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

// statfsDir is unix.Statfs limited to directories.
func statfsDir(path string, stat *unix.Statfs_t) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return unix.ENOTDIR
	}
	return unix.Statfs(path, stat)
}
