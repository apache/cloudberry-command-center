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
	"os"
	"path/filepath"
	"testing"

	"github.com/apache/cloudberry-command-center/internal/config"
	"github.com/stretchr/testify/require"
)

func TestLockFile(t *testing.T) {
	for _, mode := range []string{"socket", "uds", "no sockets", "explicit"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			cfg, err := config.DefaultConfig()
			require.NoError(t, err)
			cfg.SocketFile = filepath.Join(dir, "agent.sock")
			cfg.UDSFile = filepath.Join(dir, "collector.sock")
			want := cfg.SocketFile + ".lock"
			switch mode {
			case "uds":
				cfg.SocketFile = ""
				want = cfg.UDSFile + ".lock"
			case "no sockets":
				cfg.SocketFile, cfg.UDSFile = "", ""
				t.Setenv("TMPDIR", dir)
				want = filepath.Join(dir, "cloudberry-command-center.sock.lock")
			case "explicit":
				cfg.Lockfile = filepath.Join(dir, "custom.lock")
				want = cfg.Lockfile
			}

			first := &AgentApp{Config: cfg}
			require.NoError(t, first.lockFile())
			t.Cleanup(first.unlockFile)
			_, err = os.Stat(want)
			require.NoError(t, err)

			second := &AgentApp{Config: cfg}
			err = second.lockFile()
			require.ErrorContains(t, err, want)
			require.ErrorContains(t, err, "another instance is running")
			t.Cleanup(second.unlockFile)

			first.unlockFile()
			// Keep the inode in place so every process locks the same file.
			_, err = os.Stat(want)
			require.NoError(t, err)
			require.NoError(t, second.lockFile())
		})
	}
}
