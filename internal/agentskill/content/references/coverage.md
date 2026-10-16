<!-- Managed by Son. Re-run `son skill install` to refresh. -->

# New-code coverage gate

## Check the gate

1. `son_overview {path, pr}` (or `branch`). Read `newCode.coverage` (percent) and `qualityGate`. Compare `newCode.coverage` with the threshold the user named (for example 92). Overall `metrics.coverage` is not the gate.
2. If it passes, report the number and stop.

## Find uncovered changed lines

1. `son_diff {path, target}`: local added ranges per file (`files[].path`, `files[].addedRanges`) against the merge base of `target`. `target` is the branch the PR merges into; omit it to use the repository default.
2. Intersect those ranges with the repository's own coverage report (JaCoCo, lcov, go cover profile, etc.) to list changed lines that no test executes.
3. Add tests for those lines first; then re-check with a fresh analysis.

`son_diff` is local and needs no Sonar data, so it works before CI has analysed the PR.

## Refresh timing

- Sonar updates only after the CI analysis stage finishes. A fix pushed to the PR is invisible to `son_overview` until that build completes.
- Wait for the CI build with jendral `build_wait`, then re-query once. Never loop `sleep` plus `son_overview`.
- If the value did not change after the build completed, check that the Sonar stage actually ran and uploaded coverage; do not keep re-querying.

## Reporting

State: current `newCode.coverage`, the threshold, the gap, and the specific files and line ranges still uncovered. Keep it to those facts.
