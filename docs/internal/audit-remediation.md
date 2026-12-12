# Repository audit remediation

This implements the findings from [the audit of `5c9508f`](repository-audit.md).
The original audit is historical evidence; use this document for current status.

## Implemented

| Audit area | Resolution |
| --- | --- |
| Selected diagnosis/artifact disagreement | Non-first selections rebuild artifact, fingerprint, and output hash; old winner correlation/delta is dropped. A real CLI-to-sync test verifies the transmitted artifact matches the selected result. Recording still records the original analysis; selection is an output projection. |
| Cross-repository default history | Default databases are scoped by canonical checkout root, or canonical working directory outside Git. Subdirectories and symlink aliases share the right scope. Explicit database paths remain deliberate overrides. |
| Legacy global store | Left untouched, never silently imported. Users can explicitly inspect/archive it. See [store policy](../store.md). |
| History flag wiring | Fix, workflow, inspect, and batch now forward recurrence-output intent. Batch has optional per-entry JSON history and human history lines. Fix/workflow/batch do not record extra runs. Disable flags override history. |
| Inconsistent command defaults | Analyze, workflow, fix, and batch share the same Git/reranking flag defaults and overrides; source inspection remains source-specific. |
| Catalogue loader drift | Export uses the authoritative resolved playbook catalog, including inheritance/composition and `.yml` support. Entries are validated before publication. |
| Stale/unsafe catalogue output | Generation is staged and validated; publication replaces only empty or valid generator-owned output. Unexpected files, symlinks, source overlap, missing pages, metadata disagreement, and count disagreement are rejected. Failed generation preserves previous output. |
| Archive reproducibility | A standard-library Go tool normalizes order, timestamps, modes, ownership, and compression metadata. A two-build native checksum comparison is a release/CI gate. |
| Installer integrity/upgrade safety | Releases publish `SHA256SUMS`; installer verifies before extraction, stages immutable version directories, then atomically replaces the active wrapper. Tests cover corrupt downloads, intact previous installs, and quoted/spaced paths. |
| Dead feature stacks | Removed trace construction/serialization, pack installation/discovery, retired history overview/detail views, unreachable annotation mode, obsolete repo-state merge and ranking-render helpers, and their dedicated tests. Shared report helpers and active recurrence integration tests remain. |
| Orphan coverage package | Connected through the maintainer-only `tools/check-coverage` and `make coverage-check`. Unreviewed staging cannot satisfy coverage. No new first-run command. |
| Stale generated binary | Removed the tracked Linux `gen-failure-docs` executable; generated outputs are ignored and tools run from source. |
| Output option sprawl | Retained supported aliases for compatibility but labeled evidence/scoring switches honestly as detailed-mode aliases. Removed the inaccessible annotations service toggle and retired formatter instead of creating another public feature. |
| Core/Team boundary | Sync orchestration now lives in `internal/app/team`; Core service dependency graph and command imports are tested to exclude Team flows/API transport. Hidden Team commands remain explicitly opt-in. |
| Documentation drift | Updated architecture, release boundary, store/privacy, catalogue, distribution, and provider contracts. Absent metrics/policy/quarantine fields are proposals, not shipped features. Historical release notes remain historical. |
| Memory/cancellation | Already-buffered logs are not read into another whole-input buffer; canonicalized lines are not sanitized twice. Git enrichment inherits caller cancellation. Normalization/reader parity and allocation benchmarks cover the new path. |
| Store overhead/safety | Disabled history avoids SQL history queries and unused artifact variants. Database files are owner-only; one SQLite connection preserves PRAGMA settings; deferred rollback covers all error branches. |
| CI/release completeness | Race tests, staticcheck, workflow linting, import boundaries, coverage, catalogue validation, and reproducibility complement existing fixture/Bayes/docs/smoke/security gates. Script-backed release verification delegates to the same Make gate. |

## Compatibility and rollout notes

- New default history is under `~/.faultline/repos/<scope-hash>/store.db`, not
  `~/.faultline/store.db`. This deliberately starts isolated history rather than
  misassigning old cross-repository records. `report` must run from the same
  scope as analysis; explicit paths are advanced, potentially shared overrides.
- Fix and batch now default to the same diagnosis settings as analyze/workflow.
  Both expose `--git=false` and `--bayes=false` when baseline/offline-context
  behavior is explicitly needed.
- Batch JSON additions are optional and absent without requested history;
  `batch.v1` is not renamed. Existing example/workflow snapshots are unchanged.
- The installer requires checksum manifests. Publish `SHA256SUMS` alongside
  archives before distributing it for a tag; older tags without manifests are
  rejected rather than silently installed without verification.
- Catalogue replacement is a staged rename with backup/restore on publication
  failure, not a cross-platform atomic directory exchange. Concurrent publishing
  into the same output directory is not supported; each CI run has its own tree.

## Deliberately retained or deferred

- Reachability from `./cmd` is not the only valid use of an internal helper.
  Fifteen remaining CLI-unreachable helper functions (down from 79) support schema
  round-trip tests, benchmarks, signature/metadata helpers, or store internals.
  They are not described as callable product commands. Removing all of them
  mechanically would discard useful contract coverage rather than simplify a
  user-facing feature. All are reachable when tests/benchmarks are included;
  staticcheck has no unused-code findings.
- Existing inference/reranking, source inspection, local pack inheritance,
  fragment composition, and maintainer fixture adapters remain. No evidence
  justifies removing these supported contracts or introducing a new rule DSL.
- History retention is explicitly user-managed, with documented purge/privacy
  instructions. Automatic pruning needs a separate retention/migration decision;
  it is not added as a weakly integrated command.
- SHA-256 manifests provide integrity against published metadata, not independent
  authenticity. Signed provenance/attestations require a distribution trust
  policy and remain future work.
- Core/Team enforcement is package/runtime opt-in isolation, not separate
  build-tagged distributions. Source docs now state that accurately.
- The input size cap is not a peak-memory cap. The 1 MiB buffered-log spot check
  saved about 2.1 MB of allocation versus reader acquisition after removing the
  redundant sanitizer pass. This is a single-iteration observation, not a speed
  guarantee; larger-log streaming and longer profiling remain opportunities.

## Verification

The full release gate includes tests, 215 accepted real-fixture regressions,
Bayes comparison (zero changed winners/regressions), coverage evidence for all
170 log playbooks, 294 reviewed conflict patterns, generated docs, CLI examples,
catalogue validation, all release targets, checksum verification, native archive
reproducibility, and Docker smoke.

Additional checks: all-package race tests, `go vet`, staticcheck, actionlint,
reachable-vulnerability scan, and changed-source LSP diagnostics. Targeted
regressions cover selected-artifact sync, scope isolation/legacy preservation,
permissions/transaction cleanup, history options, canonical-input equivalence,
Git cancellation, catalogue replacement/safety, and installer integrity.

No live Team backend, GitHub-hosted workflow run, native macOS execution,
independent artifact signature, or automatic retention policy is claimed.
