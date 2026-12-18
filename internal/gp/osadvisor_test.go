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
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestOSHostHelpers(t *testing.T) {
	assert.Equal(t, 200, maxStartupsValue("200"))
	assert.Equal(t, 200, maxStartupsValue("10:30:200"))
	assert.Equal(t, 50, maxSessionsValue("50"))
	assert.True(t, limitMeets("unlimited", -1, true))
	assert.True(t, limitMeets("524288", 524288, false))
	assert.False(t, limitMeets("1024", 524288, false))
	opts := splitOptions("rw,nodev,noatime,inode64")
	assert.True(t, opts["noatime"])
	assert.True(t, opts["inode64"])
}

func TestOSSimpleChecks(t *testing.T) {
	hosts := []*osAdvisorHost{
		{Hostname: "h1", Values: map[string]string{"transparent_hugepage.enabled": "always", "selinux": "disabled"}},
		{Hostname: "h2", Values: map[string]string{"transparent_hugepage.enabled": "never", "selinux": "disabled"}},
	}
	thp := osTHPCheck(hosts)
	assert.Equal(t, "warning", thp.Severity)
	assert.Contains(t, thp.Fix, "transparent_hugepage")
	selinux := osSELinuxCheck(hosts)
	assert.Equal(t, "ok", selinux.Severity)
}
