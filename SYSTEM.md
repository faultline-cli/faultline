# Faultline System

## Core Thesis

Faultline is a deterministic failure reasoning engine for CI failures.

Given a build log from a local run or CI job, Faultline should identify the most likely failure pattern, explain the root cause in plain language, materialize a structured failure artifact, and return a concrete fix with evidence pulled directly from the log.

## Product Shape

- Single-purpose CLI.
- Local-first, but easy to run inside any CI system.
- Deterministic pattern matching for authoritative detection.
- Optional deterministic Bayesian-inspired reranking for evidence fusion.
- Text output for humans.
- JSON output for agents and automation.
- Optional workflow output for local and agentic follow-up.
- First-class failure artifacts for storage, re-rendering, and remediation handoff.
- Docker-first distribution for portable CI usage.

## Main Workflow

1. Observe: read log input from a file path or stdin, then normalize the raw log into stable lines for matching.
2. Resolve: load bundled YAML playbooks, validate playbook structure, and match deterministic patterns against the normalized log.
3. Materialize: score and rank matches using explicit, stable rules, then build a deterministic differential diagnosis and first-class failure artifact.
4. Enrich: attach recent local git repository context, explicit change signals, and opt-in single-repo local history; cross-repo correlation belongs to the Team layer rather than the default local product contract.
5. Act: return the result as formatted text, JSON, workflow output, or a remediation handoff.
6. Learn: refine playbooks through deterministic fixtures, overlap review, and regression gates so future failures resolve faster.

## Primary Commands

- `faultline analyze <logfile>`
- `cat build.log | faultline analyze`
- `faultline analyze <logfile> --json`
- `faultline analyze <logfile> --git`
- `faultline analyze <logfile> --git --since 30d --repo .`
- `faultline batch <logfile> [logfile ...]`
- `faultline inspect <path>`
- `faultline fix <logfile>`
- `faultline report`
- `faultline report --json`
- `faultline list`
- `faultline explain <failure-id>`
- `faultline workflow <logfile>`

## Architectural Boundaries

- `cmd/main.go` owns CLI startup only.
- `internal/cli` owns Cobra command definitions, flag parsing, command visibility, and release-surface wiring. It should delegate product behavior instead of computing reports inline.
- `internal/app` owns Core CLI-facing orchestration across engine, store, renderer, fixtures, workflow, and output packages. It must not depend on Team application flows or API transport.
- `internal/app/team` owns explicitly requested, authenticated Team sync; `internal/teams` owns Team API transport and credentials.
- `internal/engine` owns log ingestion, source tree scanning, normalization, and analysis orchestration.
- `internal/engine/hypothesis` owns deterministic differential diagnosis across competing playbooks.
- `internal/detectors` owns detector module interfaces and target contracts.
- `internal/playbooks` owns pack resolution, YAML loading, validation, deterministic playbook ordering, and playbook overlap reporting for deterministic review of shared patterns and exclusions.
- `internal/matcher` owns log-pattern matching, evidence extraction, and baseline ranking.
- `internal/scoring` owns optional Bayesian-inspired evidence fusion, additive ranking explanations, and delta diagnosis.
- `internal/artifact` owns first-class failure artifact synchronization.
- `internal/output` owns stable serialization and output adapters.
- `internal/renderer` owns human terminal rendering.
- `internal/workflow` owns deterministic workflow handoff construction and rendering for the top-level `faultline workflow` command.
- `internal/repo` owns local git scanning, history parsing, derived signals, and diagnosis correlation.
- `internal/repo/topology` owns CODEOWNERS parsing, repository ownership graph construction, and topology signal derivation.
- `internal/fixtures` owns deterministic fixture corpora, source adapters, curation workflow, and regression gates.
- `internal/coverage` owns playbook coverage reporting from catalog metadata and fixture expectations. Coverage must measure positive fixtures, near-miss or disallowed-playbook assertions, and fixture strictness rather than only counting files.
- `internal/catalogue` exports the same resolved playbooks used by analysis and validates generator-owned outputs before replacement.
- `tools/check-coverage` connects accepted fixture evidence to release verification; `tools/release-archive` owns portable deterministic archives and checksum manifests.
- `playbooks/` owns bundled and external-pack boundaries and should contain only deterministic rule data or pack metadata.

## Core Entities

### Playbook

```go
type Playbook struct {
    ID         string
    Title      string
    Category   string
    Severity   string
    Detector   string
    BaseScore  float64
    Tags       []string
    StageHints []string
    Match      MatchSpec     // Any (OR), All (AND), None (exclusion)
    Source     SourceSpec    // Trigger/amplifier/mitigation signal matchers
    Summary    string
    Diagnosis  string
    Fix        string
    Validation string
    Workflow   WorkflowSpec  // LikelyFiles, LocalRepro, Verify steps
    Scoring    ScoringConfig
    Contextual ContextPolicy
    Hypothesis HypothesisSpec
}
```

### Result

```go
type Result struct {
    Playbook   Playbook
    Detector   string
    Evidence   []string
    EvidenceBy EvidenceBundle  // Triggers, Amplifiers, Mitigations, Suppressions
    Score      float64
    Confidence float64
    SeenCount  int
    Ranking    *Ranking  // Populated by Bayesian reranking (default; pass --bayes=false to disable)
    Hypothesis *HypothesisAssessment
}
```

### Analysis

```go
type Analysis struct {
    Results     []Result
    Context     Context          // Stage, CommandHint, Step
    Source      string
    Fingerprint string
    RepoContext *RepoContext     // Populated by default local repo enrichment unless disabled
    Delta       *Delta           // Populated when repo-aware scoring has explicit change or git context
    Differential *DifferentialDiagnosis
    Artifact    *FailureArtifact // Stable unit for storage, re-rendering, and remediation handoff
}
```

### FailureArtifact

```go
type FailureArtifact struct {
    Fingerprint         string
    MatchedPlaybook     *ArtifactPlaybook
    Evidence            []string
    Confidence          float64
    Environment         ArtifactEnvironment
    HistoryContext      *ArtifactHistoryContext
    FixSteps            []string
    CandidateClusters   []CandidateCluster
    DominantSignals     []string
    SuggestedPlaybookSeed *SuggestedPlaybookSeed
    Remediation         *RemediationPlan
}
```

### Ranking

```go
type Ranking struct {
    Mode              string   // always "bayes"
    Version           string
    BaselineScore     float64
    Prior             float64
    FinalScore        float64
    Contributions     []RankingContribution
    StrongestPositive []string
    StrongestNegative []string
}
```

## Key Invariants

- Deterministic output only.
- No ML or LLM dependence in product logic.
- Same log input must yield the same result every time.
- Playbook loading order must be stable.
- Deterministic detectors stay authoritative for matching.
- Optional Bayesian-inspired reranking may assist ranking and delta diagnosis, but it must stay explainable, additive, and reproducible.
- Local repo-aware enrichment is part of the default analysis loop; explicit flags may still disable it for narrow cases. Analyze, fix, workflow, and batch share diagnosis defaults.
- Default local persistence is checkout-scoped (directory-scoped outside Git); legacy user-global history is never merged implicitly. Recurrence output remains opt-in.
- Output selection must keep the selected result, artifact, fingerprint, and output hash coherent.
- Provider-backed CI delta belongs outside the shipped local diagnosis path.
- Evidence must come directly from matched log lines.
- JSON output must remain stable and automation-friendly.
- Text output should stay concise and actionable.
- Workflow output should stay deterministic and derived only from the analysis artifact plus local repo context.
- Playbook review output should be deterministic and should highlight exact shared patterns and exclusions.
- Docker execution should not require runtime dependencies beyond the container image.

## Non-Goals

- No hosted webhook service.
- No PR comments or provider integrations in V1.
- No dashboards or frontend UI.
- No free-core cross-repo correlation, reporting, or team aggregation product story.
- No speculative rule engine abstractions.
- No fuzzy or semantic matching.
- No runtime network calls during analysis.

## Delivery Standard

- The CLI should work the same locally and inside CI.
- The Docker image should stay small and fast to start.
- Playbooks should cover a focused set of high-value CI failures first.
- Repo docs must stay aligned with the shipped CLI product.
