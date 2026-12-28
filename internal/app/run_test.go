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

package app

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// The main loop calls Run again after a failed start.
func TestRunCanBeRepeatedAfterAFailedStart(t *testing.T) {
	busy, err := net.Listen("tcp", "[::1]:0")
	if err != nil {
		t.Skipf("no IPv6 loopback: %v", err)
	}
	defer func() { _ = busy.Close() }()
	free, err := net.Listen("tcp", "[::1]:0")
	require.NoError(t, err)
	pingPort := free.Addr().(*net.TCPAddr).Port
	require.NoError(t, free.Close())

	dir := t.TempDir()
	configFile := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(configFile, []byte(fmt.Sprintf(`
role: coordinator
listen_port: 0
socket_file: ""
uds_file: ""
lockfile: %[1]s/lock
ping_port: %[2]d
csv_port: 0
ui_port: %[3]d
app:
  logging:
    level: error
    file: %[1]s/log
  instrumentation:
    addr: "[::1]:0"
`, dir, pingPort, busy.Addr().(*net.TCPAddr).Port)), 0o600))

	for range 2 {
		require.ErrorContains(t, Run(t.Context(), configFile), busy.Addr().String())
	}
}
