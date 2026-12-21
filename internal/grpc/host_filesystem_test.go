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
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseHostMounts(t *testing.T) {
	data := "overlay / overlay rw 0 0\n" +
		"/dev/vdb1 /data0 xfs rw 0 0\n" +
		"/dev/vdb1 /data\\040dir xfs rw 0 0\n" +
		"proc /proc proc ro 0 0\n"
	mounts := parseHostMounts(data)
	require.Len(t, mounts, 4)
	assert.Equal(t, "/data0", mounts[1].MountPoint)
	assert.Equal(t, "/dev/vdb1", mounts[1].Device)
	assert.Equal(t, "xfs", mounts[1].FSType)
	assert.Equal(t, "/data dir", mounts[2].MountPoint)
}

func TestIsDiskFilesystemType(t *testing.T) {
	for _, fsType := range []string{"xfs", "ext4", "ext3", "ext2", "btrfs", "zfs", "f2fs", "vfat"} {
		assert.True(t, isDiskFilesystemType(fsType), fsType)
	}
	for _, fsType := range []string{
		"proc", "sysfs", "tmpfs", "devtmpfs", "ramfs", "cgroup2",
		"overlay", "aufs", "squashfs", "iso9660",
		"nfs", "nfs4", "cifs", "smb3", "fuse", "fuse.sshfs", "fuse.lxcfs", "glusterfs", "ceph",
		"autofs", "", "unknownfs",
	} {
		assert.False(t, isDiskFilesystemType(fsType), fsType)
	}
}

func TestStatfsWithTimeoutDoesNotBlockOnHungMount(t *testing.T) {
	release := make(chan struct{})
	var calls atomic.Int32
	hung := func(string, *unix.Statfs_t) error {
		calls.Add(1)
		<-release
		return nil
	}
	start := time.Now()
	_, ok := statfsWithTimeout(context.Background(), "/hung-test", 20*time.Millisecond, hung)
	assert.False(t, ok)
	assert.Less(t, time.Since(start), time.Second)

	// While the first call is still blocked the mount is skipped without a
	// new goroutine.
	_, ok = statfsWithTimeout(context.Background(), "/hung-test", 20*time.Millisecond, hung)
	assert.False(t, ok)
	assert.Equal(t, int32(1), calls.Load())

	close(release)
	assert.Eventually(t, func() bool {
		statfsInFlightMu.Lock()
		defer statfsInFlightMu.Unlock()
		_, busy := statfsInFlight["/hung-test"]
		return !busy
	}, time.Second, 5*time.Millisecond)

	stat, ok := statfsWithTimeout(context.Background(), "/hung-test", time.Second, func(_ string, stat *unix.Statfs_t) error {
		stat.Blocks = 42
		return nil
	})
	assert.True(t, ok)
	assert.Equal(t, uint64(42), uint64(stat.Blocks))
}

func TestStatfsWithTimeoutStopsAtContextEnd(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, ok := statfsWithTimeout(ctx, "/cancelled-test", time.Minute, func(string, *unix.Statfs_t) error {
		<-release
		return nil
	})
	assert.False(t, ok)
}

func TestIsReportedFilesystemKeepsContainerRoot(t *testing.T) {
	assert.True(t, isReportedFilesystem("overlay", "/"))
	assert.False(t, isReportedFilesystem("overlay", "/var/lib/docker/overlay2/x/merged"))
	assert.True(t, isReportedFilesystem("xfs", "/data"))
}
