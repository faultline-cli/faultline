# Local Repository History

Faultline's local SQLite store supports single-repository forensic recall.
Cross-repository coordination, shared history, and organizational reporting
belong to Faultline Team, not the default local diagnosis path.

## Defaults and scope

`faultline analyze` records matched runs automatically. History counters remain
absent from normal output unless explicitly requested. Failure to open the
store degrades to a no-op backend and does not block diagnosis.

The default path is:

```text
~/.faultline/repos/<sha256-of-canonical-checkout-root>/store.db
```

Subdirectories of the same Git checkout share a store. Different checkouts,
including separate worktrees, do not. Symlink aliases are resolved before
computing the scope. Outside Git, the canonical working directory is the scope.
`analyze`, `workflow`, `fix`, and `batch` use `--repo` for both enrichment and
store scope, even with `--git=false`; `inspect` uses its inspected path. Run
`report` from the corresponding repository (or supply its concrete store path).

A concrete `--store /path/to/store.db` or `FAULTLINE_STORE` value is an explicit
advanced override. Do not share that file between unrelated repositories:
explicit database files are not subdivided by repository.

### Legacy history

The previous user-global `~/.faultline/store.db` is left untouched and is never
silently merged into scoped stores. It may contain multiple repositories, so
automatic migration cannot safely assign its records. To inspect or export it,
use `faultline report --store "$HOME/.faultline/store.db" --json`. Keep it as an
explicit legacy archive or remove it after review; new default runs do not use it.

## Enabling and disabling recurrence output

- `--history` includes existing recurrence fields.
- A concrete store path also opts into recurrence output.
- `FAULTLINE_STORE=auto` selects default persistence without surfacing counters.
- `FAULTLINE_STORE=off`, `--no-store`, or `--no-history` disables store activity.
  The disabling flags override `--history` and remain compatibility switches.

Only `analyze` writes by default. `inspect --history` records inspected findings;
`fix`, `workflow`, and `batch` consult prior runs but do not record new ones.
Batch emits optional per-entry `history` in JSON and a concise history section
in human output. No command uses recurrence to secretly rerank diagnoses.

## What is stored

Schema v2 contains four product tables plus `schema_migrations`:

- `analysis_runs`: timestamps, surface, source path, hashes, and artifact snapshot
- `findings`: ranked diagnosis IDs, confidence, signatures, and evidence excerpts
- `signatures`: normalized signature identity and recurrence counts
- `playbook_matches`: ranked match history

Full input logs and arbitrary repository snapshots are not archived. However,
matched evidence and first-class artifact snapshots can contain sensitive log
material, local paths, commit metadata, and remediation context. Normalization
is **not secret redaction**. Sanitize logs before analysis or disable persistence
when logs may contain credentials. Merely leaving `--history` off does not
prevent `analyze` from storing matched evidence.

New default directories are owner-only, and database files are explicitly set
to mode `0600`, including concrete-path overrides on systems supporting Unix
permissions. SQLite uses a single persistent connection so connection-local
foreign-key and timeout settings remain enforced. Transactions always roll back
on failure, including artifact-serialization errors.

## Retention and removal

History is retained until the user removes it; there is no automatic expiration
or remote backup. This policy avoids silently deleting local forensic records,
but users must manage disk usage and sensitive data deliberately.

`faultline report --json` identifies the active database path. To purge a scope,
stop Faultline processes using that store, then remove that database and its
`-wal`/`-shm` sidecars. Do not remove another repository's directory or delete a
live WAL file. An empty scoped database is recreated on the next enabled run.

Automatic retention/pruning and richer inspect-specific storage policies remain
future work, not shipped command capabilities.

## Signature and output stability

`signature_hash` is a versioned SHA-256 over failure identity, normalized matched
evidence, and structured trigger attributes. Noise normalization removes common
timestamps, paths, UUIDs, addresses, and unstable IDs; it does not perform fuzzy
matching. See [Signature Hashing](./signatures.md).

- `occurrence_count` counts stored top-ranked occurrences of that signature.
- `first_seen_at` and `last_seen_at` bound those recorded occurrences.
- `seen_before` indicates an existing occurrence before the current run.
- `output_hash` excludes volatile recurrence values so repeat-run diagnosis
  comparisons remain useful as history grows.

The engine does not read SQL. The application layer attaches history after
analysis, and recurrence never changes authoritative matching. Metrics, advisory
policy, quarantine, and `--metrics-history` are not implemented in this release.

## Report companion

`faultline report` groups the current scope's stored top diagnoses by failure ID,
with count, last-seen time, and an example evidence line. It is a companion to
local diagnosis, not an organization-wide analytics surface. Additional store
queries exist for internal regression tests; there is no separate history-detail
CLI command.
