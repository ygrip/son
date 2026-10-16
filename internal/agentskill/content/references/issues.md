<!-- Managed by Son. Re-run `son skill install` to refresh. -->

# Investigating Sonar issues

## Flow

1. `son_overview {path, pr}` (or `branch`): quality gate, `metrics.*`, `newCode.issues`, `newCode.coverage`. Stop here if the question is only about the gate.
2. `son_issues {path, pr, newCode: true}` for issues the change introduced. Narrow with `severity`, `rule` (one rule key) or `status`.
3. `son_rule {path, ruleKey}` when a rule is unclear, before proposing a fix. Rule detail is merged with the project's active profile.
4. `son_issue {path, key}` for one issue in full (message, file, line, status).
5. Read the flagged source, then explain: what was detected, why the rule fired, whether it is a false positive, and the smallest fix.

## Scope

- PR: `pr: "<number>"`. Branch: `branch`. They are mutually exclusive; omit both for the project's main branch.
- `newCode: true` keeps only issues in Sonar's new-code period of that PR or branch. Without it, old debt in untouched files is included.
- `status` is comma-separated: `OPEN`, `CONFIRMED`, `FALSE_POSITIVE`, `ACCEPTED`, `FIXED`. Default is `OPEN,CONFIRMED`. Add `FIXED` only to verify a fix landed.

## Judging a finding

- False positive only when the flagged code demonstrably cannot hit the rule's failure mode. Quote the line and the reason; do not dismiss by severity alone.
- Do not claim a rule's intent from its name. Fetch `son_rule` first.
- Fix the flagged line, not the surrounding design. Prefer the smallest change that removes the finding without changing behavior.
- Do not suppress with `// NOSONAR` or exclusions unless the user asks; report the false positive instead.

## Errors

- `NO_DEFAULT_ORG` / `ORG_NOT_FOUND`: see [scans](scans.md) for resolution; call with `org` from `son org list`.
- "could not discover Sonar project": pass `projectKey` (or fix `path`); never register a project.
- Empty `issues` with a PR scope: the PR analysis may not have run yet; re-query after CI analysis finishes ([coverage](coverage.md)).
