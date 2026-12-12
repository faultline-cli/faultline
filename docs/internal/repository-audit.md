# Repository audit

Audited commit: `5c9508f` (`update-repository`). This is the historical baseline;
see [audit remediation](audit-remediation.md) for implemented fixes and remaining
limits.

Scope: CLI reachability, option wiring, Core/Team boundaries, persistence,
serialization, catalogue generation, release packaging, maintenance cost, and
verification coverage. This is an audit, not an implementation plan or a claim
that every possible defect has been found. No runtime source had been changed
at the time of this audit.

## Executive assessment

The deterministic diagnosis engine has substantial regression coverage. The
largest problems are around its edges: inconsistent command defaults, stale
artifacts after output selection, a user-global store described as single-repo,
and features retained in tests after their CLI entry points were removed.

The main simplification opportunity is to finish removing retired product
surfaces rather than add more abstractions. Preserve the working diagnosis,
workflow, explicit local pack composition, and fixture gates.

Priorities below distinguish correctness/boundary defects (P1), meaningful
maintenance or integration defects (P2), and follow-up simplifications (P3).

## P1: correctness and release-boundary defects

### 1. Selecting another diagnosis leaves the original winner's artifact

References: `internal/app/commands.go:140`,
`internal/output/output_json.go:252`, `internal/artifact/artifact.go:19`.

`selectAnalysisResults` replaces `Results` and clears the differential for a
non-first selection, but retains the original artifact, fingerprint, output
hash, and winner-correlated repository context. JSON serialization copies that
artifact unchanged.

Reproduced with this log:

```text
npm ERR! code ECONNREFUSED
npm ERR! connect ECONNREFUSED 127.0.0.1:5432
/bin/sh: docker: command not found
```

`analyze --json --select 2 --git=false --no-store` returns
`results[0].failure_id = missing-executable`, but
`artifact.matched_playbook.id = connection-refused`. The fingerprint also stays
that of the original winner. Since Team sync uploads `artifact`, a consumer can
send a different diagnosis than the selected result suggests.

Recommendation: explicitly define whether selection is presentation-only. Either
keep the whole-analysis artifact clearly separate from the selected-result
projection, or rebuild all selected-diagnosis-derived fields consistently. Add a
CLI regression asserting result/artifact identity and sync behavior.

### 2. The default local store crosses repository boundaries

References: `internal/store/store.go:53`, `internal/store/store.go:118`,
`internal/store/migrations.go:20`, `internal/store/sqlite.go:275`,
`internal/cli/helpers.go:37`, `docs/store.md:5`.

Default persistence goes to `~/.faultline/store.db`. Neither the run schema nor
signature keys include a repository identity, and report queries aggregate
without a repository filter. Normal `analyze` runs persist automatically.

Reproduced using a temporary HOME and two separate Git repositories: one
`missing-executable` analysis in each repository yielded a report count of 2
when invoked from the first repository. History is user-global, not single-repo.
This conflicts with the documented Core/Team boundary and can mislead recurrence
analysis across unrelated projects.

Recommendation: make repository identity explicit in stored runs, signatures,
and queries, or use a repository-scoped store by default. Define migration and
non-repository-input behavior before changing persistence. Also reconcile the
opt-in-history narrative with automatic persistence.

## P2: wiring and integration defects

### 3. `--history` is not forwarded consistently

References: `internal/cli/cmd_workflow.go:47`,
`internal/cli/cmd_fix.go:39`, `internal/cli/cmd_inspect.go:43`,
`internal/cli/cmd_batch.go:49`, `internal/app/store_support.go:160`.

These commands use the history flag to resolve a store, but do not populate
`AnalyzeOptions.History`. With the default `auto` store, the application then
suppresses recurrence output. `analyze` does forward the corresponding setting.

Reproduced after seeding a temporary default store: `workflow --history --json`
was identical to workflow without `--history`, with no occurrence count despite
a recorded failure. A concrete store path happens to enable history output via
a separate condition, masking the bug in path-based tests.

Recommendation: centralize shared history-option resolution. Test each command
with a temporary HOME and `--history`, not only an explicit database path.
The `fix` help text also promises writing history although its service call
passes `persist=false`; decide and document the intended behavior.

### 4. Different commands can diagnose the same input differently

References: `internal/cli/cmd_analyze.go:118`,
`internal/cli/cmd_workflow.go:79`, `internal/cli/cmd_fix.go:47`,
`internal/cli/cmd_fix.go:67`, `internal/cli/cmd_batch.go:49`.

Analyze and workflow default Bayesian reranking on. Fix defaults it off. Batch
leaves both reranking and Git enrichment at their zero values and exposes no
matching override. Fix also hardcodes Git enrichment on without the disable or
repository-selection flags available to analyze/workflow.

Thus equivalent input does not imply equivalent analysis options across the
primary workflow. This is a confirmed configuration mismatch, not a claim that
the accepted real corpus currently produces different winners: its comparison
gate reported 215 unchanged winners.

Recommendation: use a shared diagnosis-defaults constructor and explicitly
document any intentional command-specific differences. Add cross-command
parity cases with competing diagnoses, rather than only single-match fixtures.

### 5. Catalogue export bypasses authoritative loading and validation

References: `internal/catalogue/catalogue.go:206`,
`internal/catalogue/catalogue.go:248`,
`internal/catalogue/catalogue.go:656`, `internal/cli/cmd_catalogue.go:27`.

The exporter directly unmarshals YAML into `model.Playbook`, independently of
`internal/playbooks`. It does not resolve inheritance/composition through the
runtime loader. Invalid IDs are silently skipped; entry validators exist but
are not called by the export path.

Reproduced with a parent and an inheriting child: export exited successfully
while the child entry had empty category, description, and signals instead of
inherited values. This is separate from whether every current bundled child
happens to repeat enough metadata to look correct.

Recommendation: export resolved playbooks with retained source provenance and
validate all entries before writing. Do not maintain a second interpretation of
the rule schema. Move real validation into the export/validation command path.

### 6. Re-export leaves obsolete catalogue pages behind

References: `internal/catalogue/catalogue.go:162`,
`Makefile:97`, `.github/workflows/catalogue-export.yml:51`.

Export overwrites current files but does not remove pages for deleted/renamed
playbooks. Reproduced: export two entries, delete one source, export again;
manifest count became 1 but the output directory still contained two Markdown
pages. Current validation only checks that files exist and at least one page
was generated, so it cannot catch this mismatch.

Recommendation: generate into a temporary owned directory, validate an exact
file set and manifest count, then replace the generated output atomically.
Do not recursively delete an arbitrary user-supplied output directory without
an ownership/safety rule.

### 7. Release archives are not reproducible

References: `scripts/release-build.sh:30`,
`scripts/smoke-release.sh:35`, `docs/release-boundary.md`.

Two successive Linux release builds from the same clean source, version, and
toolchain produced identical executable SHA-256 hashes but different archive
hashes. Copying and archiving preserves variable staging metadata; the release
gate tests execution, not byte reproducibility.

Recommendation: normalize archive order, owner/group, timestamps, permissions,
and gzip metadata using a defined source epoch. Add a two-build hash comparison.
Cross-platform tar differences need an explicit portability decision.

## P2: retired or orphaned maintenance surface

### 8. Substantial code is reachable only from tests, not the product

The Go reachability checker reported 79 functions unreachable from `./cmd`.
Running it across all packages with tests reduced this to five: one production
helper and four test helpers. This distinction matters: test-only coverage is
not proof that a feature is connected to the shipped CLI.

High-confidence cleanup candidates:

| Surface | Evidence | Recommendation |
| --- | --- | --- |
| Retired trace flow | `internal/trace/trace.go:69`, `internal/output/output_trace.go:14`, `internal/app/analysis_pipeline.go:42`; no CLI route; LSP references to `trace.Build` are tests | Remove with its serializers/tests, or move behind an explicitly maintained diagnostic tool. Do not revive it by default. |
| Pack installation/discovery | `internal/playbooks/installed.go:27`, `internal/app/catalog_service.go:52`, `internal/app/service.go:107`; no registered `packs` command; catalog resolution does not consume installed-pack discovery | Remove the orphan install/list stack. Keep explicit `--playbook-pack` composition. The install comment's automatic-loading promise is inaccurate. |
| Old history overview/detail | `internal/app/history.go:34`; callers are tests, not Cobra commands | Remove retired views, but first retain/extract the store-opening and JSON helpers used by the live report command. |
| Coverage/robustness reporting | `internal/coverage/report.go:93`; the whole package is outside the CLI dependency graph and has no production importer | Integrate as a maintainer verification gate if needed, otherwise archive/remove. Existing tests alone do not provide release-time coverage reporting. |
| Saved-analysis replay parser | `internal/output/output_json.go:123`; no runtime caller | Keep only if an actual replay/consumer contract requires it; otherwise it expands schema maintenance without a product use case. |
| Stale repo-state merge/render helpers | `internal/engine/analyzer.go:441`, `internal/renderer/renderer_coverage.go:300` | Remove after checking test intentions; these are leftover paths, not missing first-run features. |

`loadedAnalysisInput` and `loadAnalysisInput` are unused even with tests.
Staticcheck also identifies unused helpers in source-playbook, output,
inheritance, and SQLite tests.

Not all 79 functions should automatically be deleted. Some are compatibility
wrappers or useful library helpers, and the checker is scoped to the CLI root.
The table reflects manual caller and command-tree checks, not graph guesses.
Source-scanner testdata, hidden fixture commands, catalogue export, and Team
auth/sync are not dead simply because they are hidden.

### 9. Architecture docs promise absent capabilities and contradict live behavior

References: `docs/architecture.md:143`, `docs/architecture.md:216`,
`docs/store.md:48`, `docs/github-action-contract.md:20`,
`docs/gitlab-ci-contract.md:18`, `docs/architecture.md:254`.

Examples:

- `--metrics-history` is documented but not registered.
- Metrics/policy fields and workflow hints are described as available, but the
  current runtime model/output does not implement those fields.
- Architecture describes persistence as opt-in, while analyze stores by default.
- The architecture's pre-Team gate requires Team use-cases in a separate
  application package and an import-boundary check. Live `app.Sync` and root
  Team command registration already exist without that separation.

Recommendation: label future capabilities as proposals or remove their shipped
claims. Update boundary decisions to match reality rather than leave stale
blocking gates. Add small documentation/flag/schema contract checks.

## P3: simplification and further improvements

### 10. A stale generated executable is committed

The root `gen-failure-docs` file is a tracked, executable Linux ELF of about
5.1 MiB, built using Go 1.25.8 from a dirty historical source tree. The supported
Make targets run `./tools/gen-failure-docs` from source instead.

Recommendation: remove the binary, ignore that output name, and keep build
artifacts under `bin/` or `dist/`. This avoids stale execution and needless
checkout/container-context weight.

### 11. Output and option aliases increase maintenance without distinct behavior

References: `internal/app/commands.go:98`, `internal/output/output.go:43`,
`internal/app/commands.go:29`, `internal/cli/surface.go:36`.

`--show-evidence` and `--show-scoring` both merely promote output to detailed
mode. Summary/raw views duplicate quick/detailed modes. Fix is available as
both a command and a focused analyze view. `CIAnnotations` has a service branch
but no CLI option assigning it; static call reachability alone misses this kind
of configuration-unreachable path. Command visibility is separately encoded in
a manifest and imperative Cobra flags, albeit with surface tests.

Recommendation: choose canonical presentation controls, retain only justified
compatibility aliases, and avoid documenting aliases as independent features.
Remove inaccessible service toggles unless an explicit integration calls them.
Do not introduce another generic option framework just to deduplicate flags.

### 12. Tighten performance, persistence, and delivery contracts

- `internal/app/analysis_pipeline.go:24` buffers input, then passes it to engine
  code that buffers it again (`internal/engine/analyzer.go:681`). Normalization
  also copies/splits the log multiple times. The 100 MiB input cap is not a
  100 MiB peak-memory guarantee. Prefer one owned input buffer and benchmark
  representative large logs before increasing limits.
- `internal/app/store_support.go:48` captures history and constructs three
  synchronized artifact variants even when recurrence is not requested. Keep
  the history-off path direct and avoid duplicate work where measurements
  justify it.
- `internal/repo/scanner.go:59` uses a new background context for each Git call,
  rather than the caller's cancellation; its per-command timeout is not an
  overall analysis budget. Thread context through optional enrichment.
- `internal/store/sqlite.go:89` conditionally rolls back based on a local error
  variable; early returns using a separate marshal error bypass that cleanup.
  An unconditional deferred rollback is simpler and safe after commit. SQL
  connection-local PRAGMAs also deserve multi-connection tests/configuration.
- Automatic persistence retains evidence/artifact snapshots without a
  repository-scoped retention/purge policy. Specify retention, sensitive-data
  handling, and explicit-store permissions instead of treating the store as
  cost-free enrichment.
- `install.sh:132` downloads/extracts without checksum or signature verification;
  release generation publishes no verification manifest. Add checksums and,
  ideally, provenance/signature verification. Stage upgrades before removing the
  previous playbooks/binary so failures do not leave a partial installation.
- Run race tests and workflow linting in CI, and make catalogue validation part
  of a comprehensive release gate. Catalogue workflow path filters also omit
  model and toolchain changes that can affect its output/build.

## Features to keep narrow, not delete indiscriminately

The matching, reranking, and differential layers are substantial, but raw size
is not proof that they are unnecessary. The accepted real corpus currently
shows no changed top-1 winners with reranking: 215 unchanged cases. Keep targeted
ambiguous/adversarial cases that demonstrate what each ranking layer contributes
before expanding it further. Compare accuracy, explanation value, latency, and
allocation costs rather than removing a layer solely because one corpus ties.

Inheritance is used by a bundled rule, so it is not dead. Reusable matcher
fragments and partial groups have no observed bundled-rule adoption; they may
still serve external packs. Require an actual supported use case and fixtures
before expanding these mini-languages. Preserve their existing contracts unless
making an explicit compatibility decision.

Hidden fixture ingestion is live maintainer infrastructure and feeds regression
gates; it is not unused product code. Moving network adapters and catalogue
publication into maintainer tools is an optional packaging simplification, not
a correctness fix or authorization to remove the workflows.

## Verification and limitations

Checks from the preceding maintenance pass passed: full release validation
including Docker, all Go tests, race tests, vet, module verification, workflow
linting, and vulnerability scanning. No source code changed between that pass
and this audit.

Additional audit checks:

- `deadcode@v0.54.0 ./cmd`: 79 CLI-unreachable functions.
- `deadcode@v0.54.0 -test ./...`: five unreachable functions including test helpers.
- `staticcheck@v0.8.2 ./...`: 12 findings, consisting of unused production/test
  helpers and style simplifications; no broad staticcheck-clean claim is made.
- Reproduced selected-result/artifact mismatch, cross-repo default aggregation,
  ineffective workflow history flag, unresolved/invalid catalogue entries,
  stale catalogue output, and non-reproducible release archives.

Versioned analysis tools were run using the repository-selected Go toolchain;
without that override, their module's older toolchain cannot analyze Go 1.27.
Temporary repros used isolated directories/HOME values. No real credentials or
remote Team endpoints were used. GitHub-hosted action execution, live Team
integration, native macOS execution, and exhaustive external-pack compatibility
were not verified. The cached review graph contains low-confidence name-only
edges; findings above rely on source, Go package reachability, LSP callers, or
reproduction rather than inferred graph cycles.

## Recommended order of work

1. Add regressions and fix selection/artifact coherence and repository isolation.
2. Unify diagnosis/history options across commands.
3. Use one resolved catalogue model; validate and atomically replace exports.
4. Delete or isolate retired trace/history/pack-install paths and stale binaries.
5. Align docs and Core/Team package boundaries with what actually ships.
6. Add reproducibility, integrity, memory, retention, and integration gates.
