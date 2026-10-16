<!-- Managed by Son. Re-run `son skill install` to refresh. -->

# Local scans and project/org resolution

## When to scan

Do not run `son_scan` by default or before every push. Scan only when a fresh local analysis materially helps: reproducing an issue, checking that a fix removes it, findings missing from remote state, or an explicit pre-PR validation. For existing remote findings use `son_overview` / `son_issues` instead.

## Preflight, then scan

1. `son_doctor {path}` with the absolute repository path. Read `checks`; stop on a failed check and report it.
2. Resolve the exact Sonar `projectKey` from repository configuration (`sonar-project.properties` `sonar.projectKey`, `SONAR_PROJECT_KEY`, build files) or Punakawan metadata. Do not infer it only from the directory name.
3. Resolve `org` (below).
4. If `son_doctor` reports that the explicitly resolved project does not exist, skip the scan. Never auto-register a Sonar project.
5. `son_scan {path, target, projectKey, org}`: use the actual target branch and the same `path`, `projectKey`, `org` as the doctor call. For a PR add `pr` (requires `target`). Set `ceTimeout` (for example `10m`) only when the Compute Engine task is slow; `noBuild` skips the build step.

## Org resolution order

`org` argument, then the org bound to the repository, then the global default org. Failures:

- `NO_DEFAULT_ORG`: nothing resolved. Run `son org list`. Use the sole configured org; when several are plausible, ask the user instead of guessing.
- `ORG_NOT_FOUND`: the named org does not exist; pick one from `son org list`.
- Do not call `son org list` again after choosing; retry the tool once with `org`.

## Configuration commands (CLI, not MCP)

- `son org list`, `son org current --dir <path>` show what resolves for a repo.
- `son org bind <name> --dir <path>` binds a repo to an org only when the user asks.
- `son config show`, `son config validate` for connection problems.
- `son config reload` makes a running `son mcp` pick up config changes; no restart needed.

## Output

`son_scan` returns issues and the quality gate for added lines. Summarize new issues by rule and file; do not echo the whole result.
