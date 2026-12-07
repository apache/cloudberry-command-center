<!--
  Licensed to the Apache Software Foundation (ASF) under one or more
  contributor license agreements. See the NOTICE file distributed
  with this work for additional information regarding copyright
  ownership. The ASF licenses this file to You under the Apache
  License, Version 2.0 (the "License"); you may not use this file
  except in compliance with the License. You may obtain a copy of the
  License at

     http://www.apache.org/licenses/LICENSE-2.0

  Unless required by applicable law or agreed to in writing, software
  distributed under the License is distributed on an "AS IS" BASIS,
  WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or
  implied. See the License for the specific language governing
  permissions and limitations under the License.
-->

# Troubleshooting

## Lockfile location and permissions

By default, the agent creates its lockfile next to `socket_file`, appending
`.lock` to the socket path (for example, `/tmp/cloudberry-command-center.sock.lock`). The socket
directory must already exist and be writable by the OS user running the agent.
This allows the agent to start as the database OS user without creating a
privileged directory under `/var/run`.

If `socket_file` is disabled, the lockfile is derived from `uds_file` instead.
If both sockets are disabled, it is `cloudberry-command-center.sock.lock` in the OS temporary
directory. To override the derived path, set a nonempty `lockfile`:

```yaml
lockfile: /path/to/writable/agent.lock
```

The lockfile is retained on shutdown; the OS releases its lock when the process
exits. Agents sharing a socket must use the same lockfile path.

