# Son

<p align="center">
  <img src="assets/son.webp" alt="Son — Are you linting, son?" width="960">
</p>


Son is a local CLI and MCP frontend for SonarQube. It snapshots source state into an isolated temporary repository, runs project-aware Sonar analysis, then reports new-code issues and the Quality Gate.

Son analyzes with project context; it does **not** limit scanner input to changed files. It reports the diff.

## What it supports

- SonarQube Server Developer Edition or newer, using branch/reference analysis.
- SonarQube Cloud on `https://sonarcloud.io` and `https://sonarqube.us`.
- Dirty repositories: committed, staged, unstaged, deleted, renamed, executable-bit, and non-ignored untracked changes.
- Maven, Gradle, and generic `sonar-scanner` projects.
- Terminal, JSON, and MCP stdio interfaces backed by one application service layer.

## Requirements

- Git with a normal named branch, complete history, a merge base with target, no conflicts, no sparse checkout, and no submodules.
- SonarQube branch- or pull-request-analysis access for the configured project.
- A supported project runner:
  - Maven: `./mvnw` (`mvnw.cmd` on Windows), then `mvn` on `PATH`.
  - Gradle: `./gradlew` (`gradlew.bat` on Windows), then `gradle` on `PATH`.
  - Generic: `sonar-scanner` on `PATH`, or `--scanner <path>`.
- Go 1.25+ only when building from source (not required for prebuilt single-binary releases).

For generic projects, Son needs `sonar-scanner` on `PATH` or `--scanner <path>`.

## Install

Son ships as a self-contained static single binary for macOS (`amd64`, `arm64`), Linux (`amd64`, `arm64`), and Windows (`amd64`, `arm64`) via [GitHub Releases](https://github.com/ygrip/son/releases). No Go toolchain is required.

### macOS and Linux (recommended)

```bash
curl -fsSL https://raw.githubusercontent.com/ygrip/son/main/scripts/install.sh | sh
```

The installer detects your OS and architecture, downloads the release binary, verifies its SHA-256 checksum against `checksums.txt`, installs it to `$HOME/.local/bin/son`, and configures detected MCP clients and agent skills.

Supported environment overrides:

- `SON_VERSION=v0.1.0` — pin a specific release tag (defaults to `latest`).
- `SON_INSTALL_BIN=/usr/local/bin` — change the install directory (defaults to `$HOME/.local/bin`).
- `SON_NO_CONFIGURE=1` — skip automatic `son mcp install` and `son skill install`.

### Windows (PowerShell)

```powershell
irm https://raw.githubusercontent.com/ygrip/son/main/scripts/install-windows.ps1 | iex
```

The installer downloads the matching `son-windows-<arch>.exe` release binary, verifies its SHA-256 checksum, installs it to `$HOME\.local\bin\son.exe`, adds that directory to your user `PATH`, and runs `son mcp install --client auto` and `son skill install`.

When invoked locally (`.\scripts\install-windows.ps1`), it also supports `-Version v0.1.0`, `-InstallDir <path>`, `-NoConfigure`, `-NoProfileUpdate`, and `-FromSource`.

### Download a binary manually

Download the binary for your platform and `checksums.txt` from [GitHub Releases](https://github.com/ygrip/son/releases):

- `son-darwin-arm64` / `son-darwin-amd64`
- `son-linux-amd64` / `son-linux-arm64`
- `son-windows-amd64.exe` / `son-windows-arm64.exe`

Verify the checksum, mark it executable (macOS/Linux), and place it on your `PATH` as `son` (or `son.exe`):

```bash
shasum -a 256 -c checksums.txt --ignore-missing
chmod +x son-darwin-arm64
mv son-darwin-arm64 ~/.local/bin/son
```

### Install with Go or build from source

```bash
go install github.com/ygrip/son/cmd/son@latest
```

Or from a local checkout:

```bash
git clone https://github.com/ygrip/son.git
cd son
go build -trimpath -ldflags="-s -w" -o son ./cmd/son
```

For the legacy macOS interactive `SONAR_*` environment-wrapper setup from source, run `./scripts/install-macos.sh`.

## Configuration

Required connection environment variables:

```bash
export SONAR_HOST_URL='https://sonarcloud.io'
export SONAR_TOKEN='…'
```

For SonarQube Cloud, organization is also required:

```bash
export SONAR_ORGANIZATION='my-organization'
```

Provide project key per scan—normally from invoking agent—rather than setting it globally:

```bash
son scan --project my-project
```

An exact Sonar key is preferred. Son also resolves a unique project name or key suffix such as `demo-project` to `com.example.demo:demo-project`; ambiguous aliases fail and list matching keys.

When no project is supplied, Son searches the configured Sonar instance using a locally discovered name: a Maven `pom.xml` `artifactId`, else a Gradle `settings.gradle`/`settings.gradle.kts` `rootProject.name`, else the current repository directory name. One exact name/suffix match is selected; zero matches warns with `--project` remediation, and multiple matches require an exact key. This discovery applies to every project-aware command — `scan`, `doctor`, `overview`, `issues`, `security`, and `profile project`/`export` — not only `scan`.

`SONAR_PROJECT_KEY` and root `sonar-project.properties` remain supported for fixed-project workflows.

Optional environment variables:

```bash
export SONAR_PROVIDER='auto' # auto, server, or cloud
```

Configuration precedence is:

```text
CLI flag > environment > root sonar-project.properties > default
```

`SONAR_HOST_URL` and `SONAR_TOKEN` are environment-only. Son never accepts a token CLI or MCP argument. `SONAR_HOST_URL` must not include userinfo.

Supported root `sonar-project.properties` values are:

```properties
sonar.projectKey=my-project
sonar.organization=my-organization
sonar.provider=auto
son.target=main
sonar.mode=auto
son.scanner=/path/to/sonar-scanner
```

Provider selection defaults to `auto`: `sonarcloud.io` and `sonarqube.us` select Cloud; all other hosts select Server. Cloud requires an organization.

## Multi-org configuration

For projects touching more than one Sonar connection, Son also supports a named-organization global config (`config.toml`, `$SON_CONFIG` to override its path) instead of `SONAR_*` environment variables:

```bash
son org setup work                     # interactive wizard: type, URL, token storage
son org setup work --non-interactive --type server --url https://sonar.example.test --token-env SONAR_WORK_TOKEN
son org list
son org show work [--json]
son org default work                   # set the global default org
son org edit work [...same flags as org setup]
son org remove work [--yes]
son org test [name]                    # verify connectivity/auth for an org (defaults to the resolved org)
```

`son org setup` is a safe upsert: running it again for an existing name updates that organization in place (only the fields you pass) instead of failing or creating a duplicate.

A token is stored as an environment variable reference (`--token-env`), an OS keychain reference (`--token-keychain`), or plaintext (`--token`, discouraged); `son org show` never prints a resolved token.

Bind a repository to one org so every command run inside it resolves without `--org`:

```bash
son org bind work
son org unbind
son org current [--json]
```

Org resolution precedence is `--org` flag > project binding (`.son.toml`) > global default org.

```bash
son config path
son config show [--json]
son config validate
son config reload                      # notify a running `son mcp` to pick up config.toml changes
```

`son mcp` holds an immutable in-memory snapshot of `config.toml` for its whole process lifetime; `son config reload` (or any `son org`/`son config` write) notifies it over a local IPC channel so long-running MCP sessions never need a restart to see a new org, token, or default.

## Querying Sonar

Beyond `scan`/`doctor`, Son can query an existing Sonar analysis directly — useful for an agent that already knows a project's key and wants issue/security/rule detail without re-running a scan. Every query command accepts `--org <name>`, `--project <key>` (falls back to project binding or root `sonar-project.properties`), and `--json` for the stable Envelope contract (`{schemaVersion, org, project, data}`):

```bash
son overview [--org <name>] [--project <key>] [--branch <name> | --pr <key>] [--json]
son issues [--org <name>] [--project <key>] [--branch|--pr] [--severity <sev>] [--rule <key>] [--status <status,...>] [--json]
son issue <key> [--org <name>] [--project <key>] [--json]

son security [--org <name>] [--project <key>] [--branch|--pr] [--issues] [--hotspots] [--status <status,...>] [--json]
son security issue <key> [--org <name>] [--project <key>] [--json]
son hotspot <key> [--org <name>] [--json]

son profile list [--org <name>] [--json]
son profile project [--org <name>] [--project <key>] [--json]
son profile export --project <key> [--language <lang>] [--org <name>] [--json]

son rule get <rule-key> [--org <name>] [--project <key>] [--json]
son rule search "<query>" [--language <lang>] [--org <name>] [--json]
```
`son issues` defaults to `OPEN,CONFIRMED` statuses. `--status` accepts a comma-separated list of `OPEN`, `CONFIRMED`, `FALSE_POSITIVE`, `ACCEPTED`, or `FIXED` (Sonar's current `issueStatuses` vocabulary — the older `OPEN/CONFIRMED/REOPENED/RESOLVED/CLOSED` `statuses` values are deprecated on Sonar's side and not used here), for example `--status OPEN,CONFIRMED,ACCEPTED`; text output includes each issue's status. `son security`'s vulnerability listing (not hotspots, which use their own `TO_REVIEW`/`REVIEWED` status) defaults to and accepts `--status` the same way.


`son rule get` returns the *effective* rule: base severity/parameters merged with the project's active quality-profile overrides when `--project` is given. Quality-profile and rule lookups are backed by an on-disk cache under the OS cache directory (freshness-checked against the profile's live update marker on every read, so a stale cache is never served); set `SON_NO_CACHE=1` to bypass it.

## CLI

```bash
son version # or: son --version
son doctor
son scan
```

Scan another target or repository:

```bash
son scan --target develop /path/to/repository
```

Run pull request analysis with an explicit PR key and locally available target:

```bash
son scan --pr 42 --target develop /path/to/repository
```

`--pr` requires `--target`. Son does not discover PR keys from Git remotes or provider APIs.

Useful options:

```text
--provider auto|server|cloud
--organization <organization>
--project <key-or-name>
--target <branch>                 # optional supplier/PR target
--pr <key>                        # pull request analysis; requires --target
--mode auto|maven|gradle|generic
--scanner <path>
--no-build
--ce-timeout <duration>           # Compute Engine wait timeout, e.g. 10m (default 5m)
--output <path>                   # atomically store detailed ScanResult JSON
--strict-lines
--json
--verbose
--keep-temp
```

`--mode auto` rejects projects that expose both Maven and Gradle roots. `--no-build` changes Maven to the qualified Sonar goal and Gradle to `sonar`; generic scans are unchanged.

### Output and exits

Default output is concise and repository-relative. `--json` emits the structured scan or doctor result to stdout. `--output <path>` atomically writes the same detailed agent-friendly `ScanResult` JSON with owner-only file permissions. `--verbose` sends redacted runner command, working directory, and logs to stderr. `--keep-temp` preserves temporary local resources and reports their path.

| Exit | Meaning |
| ---: | --- |
| 0 | Scan passed, or doctor is ready. |
| 1 | Retained issue exists or Quality Gate failed. |
| 2 | Configuration, repository, or capability failure. |
| 3 | Build or scanner failure. |
| 4 | Sonar/API/network failure. |
| 5 | Internal or local-cleanup failure. |

## Git safety

Son creates a synthetic snapshot using a temporary index and temporary Git object database. It uses a fixed temporary identity and never changes the source branch, `HEAD`, real index, working files, source refs, or source object storage.

The scan workspace is a temporary repository with object alternates and detached synthetic `HEAD`. Local resources are removed in reverse order on success, failure, signals, and context cancellation unless `--keep-temp` is set.

When `--target` is supplied by an agent, CI system, or caller, Son resolves an explicit fully qualified ref, then `refs/heads/<target>`, then `refs/remotes/origin/<target>`; local wins over origin. Without `--target`, Son compares the synthetic snapshot to the current branch upstream, then `origin/HEAD`; this includes local commits not yet pushed and all non-ignored worktree changes. If neither exists, it compares against local `HEAD`, covering the working-tree diff.

## Sonar analysis behavior

Branch mode creates an anonymous temporary branch for each submission. For Server it sends `sonar.newCode.referenceBranch`; for Cloud it sends `sonar.organization` and `sonar.branch.target` (and `sonar.region=us` for the US host). Son checks branch-analysis capability but does not require the target to appear in Sonar first. The isolated repository exposes the resolved target SHA as `refs/remotes/origin/<target>` so the scanner can use local SCM history.

PR mode sends `sonar.pullrequest.key`, `sonar.pullrequest.branch`, and `sonar.pullrequest.base`. It queries issues using the PR key and preserves the Sonar PR analysis for history and incremental analysis.

After scanner success, Son reads `report-task.txt`, requires `ceTaskId`, validates any reported URL origin, polls that exact Compute Engine task, requests its exact `analysisId` Quality Gate, and pages temporary-branch issues in the new-code period. It never uses a latest-analysis query.

Temporary remote branches are deleted best-effort after branch submissions. PR analyses are not deleted. Permission or provider cleanup failures become visible warnings and do not replace valid scan results.

By default, all provider new-code issues are retained. `--strict-lines` retains only issues with a primary line intersecting a repository-relative added range. Quality Gate status is never filtered.

## Git hooks

Install an optional, non-overwriting `pre-push` hook:

```bash
son hook install pre-push
```

The hook scans local unpushed changes with `--strict-lines` by default. Give it a supplier-provided target branch when pushes should be checked against a PR base:

```bash
son hook install pre-push --target main
```

`--target` is the diff baseline, not the branch that triggers the hook. Restrict hook execution to pushed branch names with a POSIX shell glob:

```bash
son hook install pre-push --only-branch 'release/**'
```

For a release push, combine both controls:

```bash
son hook install pre-push --only-branch 'release/**' --target main
```

Son refuses to overwrite an existing `pre-push` hook. Merge the generated command yourself when a hook already exists. Set `SONAR_SKIP_HOOKS=1` to bypass one installed hook invocation. If `son` is absent from `PATH`, the hook warns and permits the push rather than breaking an existing workflow.

## MCP

Son uses stdio. It must not run as a detached background daemon: each MCP client owns, starts, and stops its own `son mcp` process on demand.

Installers automatically configure detected Codex and Claude Code clients. Configure them again or select one client explicitly:

```bash
son mcp install --client auto
son mcp install --client codex
son mcp install --client claude
```

The installers also run `son skill install`, which writes the embedded Son agent skill (`SKILL.md` plus lazy `references/`) to `~/.agents/skills/son` (Pi and Codex) and `~/.claude/skills/son` (Claude Code) for each harness found on `PATH`. It never overwrites a file Son does not own, and `son skill uninstall` removes only Son-managed files.

Configuration never overwrites an existing `son` MCP entry, except to repair its own legacy `son-bin` Codex entry. Before changing a detected client config, Son creates a timestamped `.son-backup-*` backup. Restart the MCP client after configuration.

MCP servers launched by desktop clients do not inherit variables exported only by an interactive terminal. For an org used through MCP, store its token in the OS credential store (`son org edit <name>` and select `OS credential store`), or ensure its token environment variable is available to the desktop client. `son mcp install` registers the macOS `son` launcher, which loads the installer-managed `SONAR_*` environment; it also repairs its legacy `son-bin` Codex entry.

For manual development only, start the stdio server:

```bash
son mcp
```

Stdout is reserved for JSON-RPC. Tool paths must be absolute existing directories; paths are canonicalized before use.

| Tool | Input | Result |
| --- | --- | --- |
| `son_diff` | `path`, optional `target` | structured diff; no Sonar configuration required |
| `son_doctor` | `path`, optional `target`, `pr`, `projectKey`, `organization`, `provider` | structured ordered checks |
| `son_scan` | `path`, optional `target`, `pr`, `projectKey`, `organization`, `provider`, `strictLines`, `noBuild` | structured scan result |
| `son_overview` | optional `path`, `org`, `projectKey`, `branch`, `pr` | quality gate status and headline metrics |
| `son_issues` | optional `path`, `org`, `projectKey`, `branch`, `pr`, `severity`, `rule`, `status` | issue list |
| `son_issue` | optional `path`, `org`, `projectKey`; `key` | one issue's full detail |
| `son_security` | optional `path`, `org`, `projectKey`, `branch`, `pr`, `issues`, `hotspots`, `status` | vulnerabilities and/or hotspots |
| `son_security_issue` | optional `path`, `org`, `projectKey`; `key` | one vulnerability's full detail |
| `son_hotspots` | optional `path`, `org`, `projectKey`, `branch`, `pr` | hotspot list |
| `son_hotspot` | optional `path`, `org`; `key` | one hotspot's full detail |
| `son_profiles` | optional `path`, `org` | all quality profiles on the resolved org |
| `son_project_profiles` | optional `path`, `org`, `projectKey` | quality profiles assigned to a project |
| `son_profile_rules` | optional `path`, `org`, `noCache`; `profileKey` | a profile's active rules |
| `son_rule` | optional `path`, `org`, `projectKey`; `ruleKey` | effective rule detail (profile-merged) |
| `son_rule_search` | optional `path`, `org`, `language`; `query` | rule catalog search |

Query/security/profile/rule tools accept an empty `path` — they can run purely off `org`/`projectKey` with no filesystem context, unlike `son_diff`/`son_doctor`/`son_scan`, which always require an absolute existing repository path. No MCP tool accepts a host URL or token. Gate or issue failures return a successful `son_scan` result with `passed: false`; operational failures return a redacted tool error.

## Development

```bash
go vet ./...
go test -race ./...
go build ./cmd/son
```

Normal tests use no live Sonar service. The optional live-test harness remains disabled unless `SON_E2E=1` and its required Sonar environment is supplied.

## Releases

Pushing a semantic version tag triggers `.github/workflows/release.yml`, which runs `go vet` and `go test -race`, builds stripped static single binaries (`CGO_ENABLED=0`) for macOS, Linux, and Windows (`amd64` and `arm64`), generates `checksums.txt`, and publishes a GitHub Release:

```bash
git tag v0.1.0
git push origin v0.1.0
```

You can also trigger a release manually from the GitHub Actions **Release** workflow (`workflow_dispatch`).

## License

[Apache License 2.0](LICENSE). See [licensing scope and notices](LICENSING.md) and [branding](TRADEMARKS.md).
