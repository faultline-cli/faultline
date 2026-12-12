# Contributing

Faultline accepts focused fixes, deterministic playbook improvements, and regression fixtures grounded in real CI failures.

## Prerequisites

Use Go 1.27.5 or newer (the minimum version is recorded in `go.mod`). The
Docker build uses the same Go patch release.

## Workflow

1. Keep changes small and explicit.
2. Run `make test` after code or playbook changes.
3. Run `make cli-smoke` when user-facing output, examples, packaging, or release scripts change.
4. Run `make review` after playbook changes.
5. Run `make docs-generate` after adding or modifying playbooks to regenerate the failure catalog pages and `docs/failures/llms.txt`.
6. Run `make fixture-check` if fixture or ranking behavior changes.
7. Run `go vet ./...` and `make vuln-check` after dependency or toolchain changes.
8. Run `make coverage-check` for accepted fixture evidence, `make catalogue-validate`
   for catalogue changes, and `make release-repro` for archive/installer changes.

CI runs race tests, workflow linting, Core/Team import-boundary tests, vet,
coverage/catalogue/reproducibility gates, and the pinned `govulncheck` scanner
on every pull request. The
vulnerability check requires network access and uses the current Go vulnerability
database; it is separate from deterministic, offline product analysis and release
fixtures. Weekly Dependabot checks cover Go modules, GitHub Actions, and Docker
images. Review dependency updates against the full `make release-check` gate;
keep the Go version in `go.mod`, `Dockerfile`, and source-install docs aligned.
GitHub Actions are pinned to reviewed commit SHAs with release-version comments.

Keep the shipped user narrative aligned with [`docs/release-boundary.md`](docs/release-boundary.md): core log diagnosis first, companion surfaces second, and experimental paths clearly flagged.

## Fixture Handling

Use `faultline fixtures ingest` to collect candidate cases into `fixtures/staging/` locally.

Before anything is committed:

1. Run `faultline fixtures sanitize <staging-id>` to mask known credential and identity patterns automatically.
2. Inspect the output and remove anything the sanitizer did not catch: internal hostnames, signed URLs, customer-specific identifiers, and any remaining data you would not share publicly.
3. Keep only the evidence needed to preserve the failure mode.
4. Promote accepted cases into `fixtures/real/` with a stable expectation.

The sanitizer handles a conservative set of patterns (GitHub tokens, AWS keys, Authorization headers, URL credentials, credential key=value pairs, JWTs, PEM private keys, and email addresses). It is not exhaustive. Manual review is always required before promotion.

Use `--dry-run` to preview replacements without modifying the file:

```bash
faultline fixtures sanitize <staging-id> --dry-run
```

Do not commit raw staging fixture YAML files.

## Pull Requests

Pull requests should explain the failure mode being fixed, the expected behavior change, and the validation used.

## Issues

When opening an issue, prefer the repository templates.

- Use the diagnosis-gap template when Faultline misses a CI failure or ranks the wrong playbook first.
- Use the bug-report template for crashes, broken commands, packaging problems, or documentation defects.

For diagnosis issues, include the smallest sanitized log snippet that still reproduces the problem, the expected playbook or explanation, and the actual result.
