# Faultline Distribution

Faultline is distributed as a public CLI with deterministic playbooks bundled into release artifacts.

This document covers how the binary, bundled playbooks, Docker image, and validation workflow are packaged for release.

## Public Release Contents

This repository ships:

- source code for the CLI
- bundled playbooks under `playbooks/bundled/`
- public release tarballs
- public Docker build instructions

Optional extra playbook packs can be composed on top when needed, but the default release should be useful on its own.

## Install Flow

The default adoption path is the local CLI: diagnose the failing log first, then generate the deterministic workflow handoff.

```bash
curl -fsSL https://raw.githubusercontent.com/faultline-cli/faultline/main/install.sh | sh
faultline analyze ci.log
faultline workflow ci.log --json --mode agent
```

If you need a pinned version instead of the latest release:

```bash
curl -fsSL https://raw.githubusercontent.com/faultline-cli/faultline/main/install.sh | VERSION=<tag> sh
faultline analyze ci.log
```

GitHub Actions is the strongest follow-up path when you want the same CLI artifacts attached automatically to failed workflow runs:

```bash
faultline analyze build.log --format markdown > faultline-summary.md
faultline analyze build.log --json --bayes > faultline-analysis.json
faultline workflow build.log --json --mode agent > faultline-workflow.json
```

Publish the markdown summary and upload the JSON outputs as artifacts in the failing job.

If you are working from the repository directly, install from source:

```bash
git clone https://github.com/faultline-cli/faultline
cd faultline
go build -o faultline ./cmd
./faultline analyze examples/docker-auth.log
```

Release archives are published as `faultline_<version>_<os>_<arch>.tar.gz` on the GitHub Releases page. The archive flow is:

```bash
VERSION=<tag>
archive="faultline_${VERSION}_linux_amd64.tar.gz"
curl -fL "https://github.com/faultline-cli/faultline/releases/download/${VERSION}/${archive}" -o "$archive"
curl -fL "https://github.com/faultline-cli/faultline/releases/download/${VERSION}/SHA256SUMS" -o SHA256SUMS
sha256sum --ignore-missing -c SHA256SUMS
tar -xzf "$archive"
cd "faultline_${VERSION}_linux_amd64"
./faultline analyze build.log
```

The installer verifies the selected archive against the release's `SHA256SUMS`
before extraction or installation. Releases without that manifest are rejected;
publish matching checksums before rolling out this installer for an older tag.
On macOS it uses `shasum -a 256` instead of `sha256sum`. Checksums verify integrity
against published metadata, not independent authenticity: signed provenance is
not yet shipped.

Each successful installation stages a complete immutable directory under
`<prefix>/lib/faultline/versions/`, then atomically publishes a wrapper on `PATH`
with its matching `FAULTLINE_PLAYBOOK_DIR`. Failed checksum verification or
staging does not remove the previous installation. Old version directories are
retained for manual rollback/removal; do not remove the version referenced by
the active wrapper.

For provider-specific wrapper contracts, see `docs/github-action-contract.md` and `docs/gitlab-ci-contract.md`.

## Docker Distribution

The public Docker image ships the CLI plus the bundled playbooks. A typical run looks like this:

```bash
docker run --rm \
    -v "$(pwd)":/workspace \
    faultline analyze /workspace/build.log
```

Mounted host directories make it easy to analyze local logs without extra runtime dependencies.

## Release Artifacts

Public release tarballs should contain:

- the `faultline` binary
- `playbooks/bundled/`
- `README.md`

Archives and a `SHA256SUMS` manifest are written to `dist/releases/<version>/`
by `make release-snapshot VERSION=<tag>`. Archive entries have stable ordering,
owner/group metadata, permissions, and timestamps. `SOURCE_DATE_EPOCH` overrides
the default source-commit timestamp; gzip metadata is normalized too.
`make release-repro` builds the native archive twice and compares checksums.

The current release snapshot script builds archives for:

- `darwin/amd64`
- `darwin/arm64`
- `linux/amd64`

## Release Workflow

Tagged releases should continue to run this sequence:

1. `make release-check VERSION=<tag>`
2. `WITH_DOCKER=1 IMAGE=faultline-release-smoke make release-check VERSION=<tag>` when the container contract changed
3. publish release archives **and SHA256SUMS** to the GitHub release created from that tag

`make release-check` includes tests, accepted-fixture regression and coverage,
Bayes comparison, playbook review, generated-doc checks, CLI smoke tests,
catalogue validation, archive generation/checksum verification, release smoke,
and native archive reproducibility. CI also runs race tests, workflow linting,
vet, and reachable-vulnerability checks.
