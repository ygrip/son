<!-- Managed by Son. Re-run `son skill install` to refresh. -->

# Vulnerabilities and security hotspots

Vulnerabilities (issues of security type) and hotspots (code needing human review) are separate objects with separate detail tools.

## Flow

1. `son_security {path, pr, newCode: true}`: vulnerabilities and hotspots together. Narrow with `issues: true` (vulnerabilities only) or `hotspots: true` (hotspots only).
2. Vulnerability detail: `son_security_issue {path, key}` with a key from step 1.
3. Hotspot list on its own: `son_hotspots {path, pr, newCode: true}`. Hotspot detail: `son_hotspot {path, key}`.
4. `son_rule {path, ruleKey}` when the rule text is needed to judge it.
5. Read the flagged source; explain the exposure, whether the data is actually attacker-controlled, and the smallest fix.

## Arguments

- `pr` / `branch` scope the query; `newCode: true` keeps only the change's new-code period.
- `status` (vulnerabilities only) is comma-separated: `OPEN`, `CONFIRMED`, `FALSE_POSITIVE`, `ACCEPTED`, `FIXED`; default `OPEN,CONFIRMED`.
- `son_hotspot` takes `key` plus `path`/`org`; no `projectKey`.

## Judgement

- A hotspot is not a confirmed vulnerability. Decide from the code: is the input trusted, is the sink reachable, does an existing control already cover it. Say which.
- Treat a vulnerability as real until the code shows otherwise; quote the evidence for a false positive.
- Never mark, accept, or change status in Sonar; Son is read-only. Report the recommendation to the user.
- Do not paste secrets found in flagged code into the reply; reference file and line.

## Errors

- `NO_DEFAULT_ORG` / `ORG_NOT_FOUND`: pass `org` (see [scans](scans.md)).
- Empty results for a PR: analysis may be pending; re-query after the CI analysis build finishes, never in a sleep loop.
