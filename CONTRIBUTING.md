<!--
  Licensed to the Apache Software Foundation (ASF) under one
  or more contributor license agreements.  See the NOTICE file
  distributed with this work for additional information
  regarding copyright ownership.  The ASF licenses this file
  to you under the Apache License, Version 2.0 (the
  "License"); you may not use this file except in compliance
  with the License.  You may obtain a copy of the License at

   http://www.apache.org/licenses/LICENSE-2.0

  Unless required by applicable law or agreed to in writing,
  software distributed under the License is distributed on an
  "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
  KIND, either express or implied.  See the License for the
  specific language governing permissions and limitations
  under the License.
-->

# Contributing

Apache Cloudberry community welcomes contributions from anyone, new and
experienced! We appreciate your interest in contributing. This guide will help
you get started with contributing to Cloudberry Command Center.

## Code of Conduct

Everyone who participates in Apache Cloudberry, either as a user or a
contributor, is obliged to follow our community [Code of
Conduct](./CODE-OF-CONDUCT.md). Every violation against it will be reviewed
and investigated and will result in a response that is deemed necessary and
appropriate to the circumstances. The moderator team is obligated to maintain
confidentiality regarding the reporter of an incident.

Some behaviors that contribute to creating a positive environment include:

* Use welcoming and inclusive language.
* Respect differing viewpoints and experiences.
* Accept constructive criticism gracefully.
* Foster what's best for the community.
* Show empathy for community members.

## Getting Help

* Report bugs through [GitHub
  Issues](https://github.com/apache/cloudberry-command-center/issues).
* Ask questions and share ideas in [GitHub
  Discussions](https://github.com/apache/cloudberry/discussions) of the main
  Apache Cloudberry repository.
* Discuss development topics on the [dev mailing
  list](https://cloudberry.apache.org/community/mailing-lists) or in
  [Slack](https://inviter.co/apache-cloudberry).
* Do **not** report security vulnerabilities in public. Follow the
  [Security Policy](./SECURITY.md) instead.

## Development Environment

You need the following tools to build and test the project:

| Tool | Notes |
|------|-------|
| Go 1.25+ | See `go.mod`. |
| `buf` CLI, `protoc-gen-go`, `protoc-gen-go-grpc` | Installed by `make genproto` with `go install`. Make sure `$(go env GOPATH)/bin` is on your `PATH`. |
| Node.js 18+ | Only needed when you change the Web UI under `web/`. |
| `golangci-lint` v2 | Needed for `make lint`. |

See [README.md](./README.md) and [AGENTS.md](./AGENTS.md) for build details and
the project layout.

## GitHub Contribution Workflow

1. Fork this repo to your own GitHub account.
2. Clone down the repo to your local system.

```
git clone https://github.com/your-user-name/cloudberry-command-center.git
```

3. Add the upstream repo. (You only have to do this once, not every time.)

```
git remote add upstream https://github.com/apache/cloudberry-command-center.git
```

4. Create a new branch to hold your work.

```
git checkout -b new-branch-name
```

5. Work on your new code. See [Before You Submit](#before-you-submit) for
   the checks your change should pass.

6. Commit your changes. See [Commit Messages](#commit-messages).

```
git add <the change files>
git commit
```

7. Push your changes to your GitHub repo.

```
git push origin new-branch-name
```

8. Open a PR (Pull Request).

Go to the repo on GitHub. There will be a message about your recently pushed
branch, asking if you would like to open a pull request. Follow the prompts,
compare across repositories, and submit the PR.

9. Get your code reviewed.
10. Congratulations! Once your PR is approved, and passes the CI/CD without
errors, then the code will be merged. Your code will be shipped in the recent
future releases.

## Before You Submit

Run these checks locally before opening a PR. CI runs the same checks.

* Format the code:

  ```
  make fmt
  ```

* Run the linter:

  ```
  make lint
  ```

* Run the unit tests. We use [Ginkgo](https://onsi.github.io/ginkgo/) and
  [Gomega](https://onsi.github.io/gomega/), and the tests run with the race
  detector enabled:

  ```
  make unittest
  ```

* If you change any `.proto` file under `api/proto/`, regenerate the stubs and
  commit the generated `*.pb.go` files together with your change. CI fails if
  the generated files are out of date.

  ```
  make genproto
  ```

* If you change the ClickHouse sink under `internal/sink/clickhouse/`, run the
  integration tests against a local ClickHouse server:

  ```
  CLOUDBERRY_COMMAND_CENTER_CH_ADDR=127.0.0.1:9000 \
    go test -tags=integration -count=1 ./internal/sink/clickhouse/...
  ```

* If you change the Web UI under `web/`, make sure it still builds:

  ```
  make build-ui
  ```

Some more guidelines:

* Add tests to cover your code changes.
* Follow the coding style found throughout the codebase.
* Make commits as logical units for ease of reviewing.
* Add the Apache License header to every new source file. CI runs [Apache
  RAT](https://creadur.apache.org/rat/) to check it; see the header of any
  existing `.go` file for the exact text.

## Commit Messages

Follow the commit message template of Apache Cloudberry,
[`.gitmessage`](https://github.com/apache/cloudberry/blob/main/.gitmessage):

* Write a title that summarizes what the commit does, in at most 50
  characters, without a trailing period. Start it with an imperative
  uppercase verb, for example `Fix ...`, `Add ...`, `Feature: ...`,
  `Enhancement: ...` or `Doc: ...`.
* Leave a blank line between the title and the body.
* In the body, explain *what*, *why* and *how*. Wrap lines at 72 characters.
* Add trailers as needed, one per line, such as `Reported-by:`,
  `Co-authored-by:`, or `See:` for related issues and discussions.
* If AI tools substantially assisted in writing the commit, you may note this
  with an `Assisted-by:` trailer, for example `Assisted-by: Claude Code`.

To use the template locally, download it and run:

```
git config commit.template /path/to/.gitmessage
```

## Sync your branch with the upstream

Before working on your next contribution, make sure your local repository is
up to date:

```
git checkout main
git fetch upstream
git rebase upstream/main
```
