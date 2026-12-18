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
	"testing"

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
	assert.True(t, isDiskFilesystemType("xfs"))
	assert.True(t, isDiskFilesystemType("overlay"))
	assert.True(t, isDiskFilesystemType("ext4"))
	assert.False(t, isDiskFilesystemType("proc"))
	assert.False(t, isDiskFilesystemType("sysfs"))
	assert.False(t, isDiskFilesystemType("tmpfs"))
}
