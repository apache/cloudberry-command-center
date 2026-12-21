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
)

func TestParseMemInfo(t *testing.T) {
	data := "MemTotal:       16112676 kB\nMemFree:         1922136 kB\nMemAvailable:    9000000 kB\nSwapTotal:       2097152 kB\nSwapFree:        2097152 kB\n"
	info := parseMemInfo(data)
	assert.Equal(t, uint64(16112676)*1024, info.TotalBytes)
	assert.Equal(t, uint64(9000000)*1024, info.AvailableBytes)
	assert.Equal(t, uint64(2097152)*1024, info.SwapTotalBytes)
}

func TestParseMemInfoMissing(t *testing.T) {
	assert.Zero(t, parseMemInfo("MemFree: 100 kB\n"))
}
