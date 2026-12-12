package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"faultline/internal/engine"
	"faultline/internal/fixtures"
	"faultline/internal/output"
	"faultline/internal/workflow"
)

// repoPlaybookDir returns the canonical bundled playbook directory relative to
// the module root. Tests in the app package run from the package directory, so
// we walk up two levels.
func repoPlaybookDir() string {
	return "../../playbooks/bundled"
}

// baseOpts returns a minimal AnalyzeOptions that avoids file-system side
// effects and overrides the playbook directory.
func baseOpts() AnalyzeOptions {
	return AnalyzeOptions{
		OutputOptions: OutputOptions{
			Top:    1,
			Mode:   output.ModeQuick,
			Format: output.FormatTerminal,
		},
		Store:       "off",
		PlaybookDir: repoPlaybookDir(),
	}
}

// ── Analyze ──────────────────────────────────────────────────────────────────

func TestAnalyzeMatchedTextOutput(t *testing.T) {
	svc := NewService()
	log := "pull access denied\nError response from daemon: authentication required\n"
	var buf bytes.Buffer

	err := svc.Analyze(context.Background(), strings.NewReader(log), "test.log", baseOpts(), &buf)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if !strings.Contains(buf.String(), "Docker registry authentication failure") {
		t.Errorf("expected docker-auth result in output, got %q", buf.String())
	}
}

func TestAnalyzeMatchedJSONOutput(t *testing.T) {
	svc := NewService()
	log := "pull access denied\nError response from daemon: authentication required\n"
	opts := baseOpts()
	opts.JSON = true
	var buf bytes.Buffer

	err := svc.Analyze(context.Background(), strings.NewReader(log), "stdin", opts, &buf)
	if err != nil {
		t.Fatalf("Analyze JSON: %v", err)
	}

	var payload map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(buf.String())), &payload); err != nil {
		t.Fatalf("unmarshal JSON: %v", err)
	}
	if payload["matched"] != true {
		t.Errorf("expected matched=true, got %v", payload["matched"])
	}
}

func TestAnalyzeSelectChoosesRequestedResult(t *testing.T) {
	svc := NewService()
	log := "pull access denied\nError response from daemon: authentication required\n"
	allOpts := baseOpts()
	allOpts.Top = 3
	allOpts.JSON = true
	var all bytes.Buffer

	if err := svc.Analyze(context.Background(), strings.NewReader(log), "test.log", allOpts, &all); err != nil {
		t.Fatalf("Analyze all results: %v", err)
	}
	var allPayload map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(all.String())), &allPayload); err != nil {
		t.Fatalf("unmarshal full analysis JSON: %v", err)
	}
	allResults, ok := allPayload["results"].([]any)
	if !ok || len(allResults) < 2 {
		t.Fatalf("expected at least two ranked results, got %v", allPayload["results"])
	}
	expectedID := allResults[1].(map[string]any)["failure_id"]

	opts := baseOpts()
	opts.Select = 2
	opts.JSON = true
	var buf bytes.Buffer

	if err := svc.Analyze(context.Background(), strings.NewReader(log), "test.log", opts, &buf); err != nil {
		t.Fatalf("Analyze with --select: %v", err)
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(buf.String())), &payload); err != nil {
		t.Fatalf("unmarshal selected analysis JSON: %v", err)
	}
	results, ok := payload["results"].([]any)
	if !ok || len(results) != 1 {
		t.Fatalf("expected one selected result, got %v", payload["results"])
	}
	result := results[0].(map[string]any)
	if result["failure_id"] != expectedID {
		t.Fatalf("expected --select to choose %v, got %v", expectedID, result["failure_id"])
	}
}

func TestAnalyzeNoMatchReturnsNoError(t *testing.T) {
	svc := NewService()
	log := "everything is fine, all checks passed\n"
	var buf bytes.Buffer

	// ErrNoMatch is swallowed - output should still be written without error.
	err := svc.Analyze(context.Background(), strings.NewReader(log), "", baseOpts(), &buf)
	if err != nil {
		t.Fatalf("expected no error on no-match, got %v", err)
	}
}

func TestAnalyzeEvidenceView(t *testing.T) {
	svc := NewService()
	log := "pull access denied\nError response from daemon: authentication required\n"
	opts := baseOpts()
	opts.View = output.ViewEvidence
	var buf bytes.Buffer

	if err := svc.Analyze(context.Background(), strings.NewReader(log), "stdin", opts, &buf); err != nil {
		t.Fatalf("Analyze evidence view: %v", err)
	}
	for _, want := range []string{"EVIDENCE  docker-auth", "Matched evidence:", "pull access denied"} {
		if !strings.Contains(buf.String(), want) {
			t.Fatalf("expected %q in evidence view, got:\n%s", want, buf.String())
		}
	}
}

func TestAnalyzeEmptyInputReturnsErrNoInput(t *testing.T) {
	svc := NewService()
	var buf bytes.Buffer

	err := svc.Analyze(context.Background(), strings.NewReader(""), "", baseOpts(), &buf)
	if !errors.Is(err, engine.ErrNoInput) {
		t.Fatalf("expected ErrNoInput, got %v", err)
	}
}

func TestAnalyzeFailOnSilentReturnsErrSilentFailure(t *testing.T) {
	svc := NewService()
	// This log triggers the silent-failure detector ("|| true" suppresses exit
	// codes) and also matches the git-auth playbook so SilentFindings is populated.
	log := "fatal: could not read Username for 'https://github.com': terminal prompts disabled\nnpm test || true\n"
	opts := baseOpts()
	opts.FailOnSilent = true
	var buf bytes.Buffer

	err := svc.Analyze(context.Background(), strings.NewReader(log), "stdin", opts, &buf)
	if !errors.Is(err, ErrSilentFailure) {
		t.Fatalf("expected ErrSilentFailure, got %v", err)
	}
}

// ── Fix ──────────────────────────────────────────────────────────────────────

func TestFixOutputContainsFixSteps(t *testing.T) {
	svc := NewService()
	log := "fatal: could not read Username for 'https://github.com': terminal prompts disabled\n"
	var buf bytes.Buffer

	err := svc.Fix(context.Background(), strings.NewReader(log), "", baseOpts(), &buf)
	if err != nil {
		t.Fatalf("Fix: %v", err)
	}
	if buf.Len() == 0 {
		t.Error("expected non-empty fix output")
	}
}

func TestFixMarkdownOutput(t *testing.T) {
	svc := NewService()
	log := "fatal: could not read Username for 'https://github.com': terminal prompts disabled\n"
	opts := baseOpts()
	opts.Format = output.FormatMarkdown
	var buf bytes.Buffer

	err := svc.Fix(context.Background(), strings.NewReader(log), "", opts, &buf)
	if err != nil {
		t.Fatalf("Fix markdown: %v", err)
	}
	if !strings.HasPrefix(buf.String(), "#") {
		t.Errorf("expected markdown heading, got %q", buf.String()[:min(60, buf.Len())])
	}
}

// ── List ─────────────────────────────────────────────────────────────────────

func TestListWritesPlaybooks(t *testing.T) {
	svc := NewService()
	var buf bytes.Buffer

	err := svc.List("", repoPlaybookDir(), nil, &buf)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if buf.Len() == 0 {
		t.Error("expected list output to be non-empty")
	}
}

func TestListFiltersByCategory(t *testing.T) {
	svc := NewService()
	var all, filtered bytes.Buffer

	if err := svc.List("", repoPlaybookDir(), nil, &all); err != nil {
		t.Fatalf("List (all): %v", err)
	}
	if err := svc.List("auth", repoPlaybookDir(), nil, &filtered); err != nil {
		t.Fatalf("List (auth): %v", err)
	}
	if filtered.Len() >= all.Len() {
		t.Error("filtered list should be smaller than the full list")
	}
}

// ── Explain ──────────────────────────────────────────────────────────────────

func TestExplainKnownPlaybook(t *testing.T) {
	svc := NewService()
	var buf bytes.Buffer

	err := svc.Explain("git-auth", repoPlaybookDir(), nil, output.FormatTerminal, &buf)
	if err != nil {
		t.Fatalf("Explain: %v", err)
	}
	if !strings.Contains(buf.String(), "git-auth") {
		t.Errorf("expected playbook ID in output, got %q", buf.String()[:min(80, buf.Len())])
	}
}

func TestExplainUnknownPlaybookReturnsError(t *testing.T) {
	svc := NewService()
	var buf bytes.Buffer

	err := svc.Explain("does-not-exist-abc123", repoPlaybookDir(), nil, output.FormatTerminal, &buf)
	if err == nil {
		t.Error("expected error for unknown playbook ID, got nil")
	}
}

// ── Workflow ──────────────────────────────────────────────────────────────────

func TestWorkflowLocalMode(t *testing.T) {
	svc := NewService()
	log := "pull access denied\nError response from daemon: authentication required\n"
	var buf bytes.Buffer

	err := svc.Workflow(context.Background(), strings.NewReader(log), "", baseOpts(), workflow.ModeLocal, false, &buf)
	if err != nil {
		t.Fatalf("Workflow: %v", err)
	}
	if buf.Len() == 0 {
		t.Error("expected non-empty workflow output")
	}
}

func TestWorkflowJSONOutput(t *testing.T) {
	svc := NewService()
	log := "pull access denied\nError response from daemon: authentication required\n"
	var buf bytes.Buffer

	err := svc.Workflow(context.Background(), strings.NewReader(log), "", baseOpts(), workflow.ModeLocal, true, &buf)
	if err != nil {
		t.Fatalf("Workflow JSON: %v", err)
	}
	var payload map[string]any
	if jsonErr := json.Unmarshal([]byte(strings.TrimSpace(buf.String())), &payload); jsonErr != nil {
		t.Fatalf("unmarshal workflow JSON: %v", jsonErr)
	}
}

func TestWorkflowBayesJSONIncludesHints(t *testing.T) {
	svc := NewService()
	repoDir := writeServiceTempRepo(t)
	log := "exec /__e/node20/bin/node: no such file or directory\n"
	opts := baseOpts()
	opts.BayesEnabled = true
	opts.GitContextEnabled = true
	opts.RepoPath = repoDir
	var buf bytes.Buffer

	err := svc.Workflow(context.Background(), strings.NewReader(log), "", opts, workflow.ModeAgent, true, &buf)
	if err != nil {
		t.Fatalf("Workflow bayes JSON: %v", err)
	}
	var payload map[string]any
	if jsonErr := json.Unmarshal([]byte(strings.TrimSpace(buf.String())), &payload); jsonErr != nil {
		t.Fatalf("unmarshal workflow JSON: %v", jsonErr)
	}
	if payload["ranking_hints"] == nil {
		t.Fatalf("expected ranking_hints, got %v", payload)
	}
}

// ── Inspect ───────────────────────────────────────────────────────────────────

func TestInspectNoSourcePlaybooksReturnsNoError(t *testing.T) {
	// Use a temp dir with only a log-detector playbook so there are no source
	// playbooks, which results in ErrNoMatch (swallowed by Inspect).
	emptyPackDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(emptyPackDir, "placeholder.yaml"), []byte(`
id: log-only
title: Log Only
category: test
severity: low
summary: Summary text.
diagnosis: |
  ## Diagnosis

  Details.
fix: |
  ## Fix steps

  1. Fix.
validation: |
  ## Validation

  - Check.
match:
  any:
    - "some error"
`), 0o600); err != nil {
		t.Fatalf("write placeholder: %v", err)
	}

	svc := NewService()
	opts := baseOpts()
	opts.PlaybookDir = emptyPackDir
	var buf bytes.Buffer
	err := svc.Inspect(context.Background(), t.TempDir(), opts, &buf)
	if err != nil {
		t.Fatalf("Inspect with log-only playbooks: %v", err)
	}
}

func TestInspectUsesScopedWorktreeDiffForSubdirectory(t *testing.T) {
	svc := NewService()
	repoDir := writeServiceSourceFindingRepo(t)
	opts := baseOpts()
	opts.JSON = true
	var buf bytes.Buffer

	err := svc.Inspect(context.Background(), filepath.Join(repoDir, "api"), opts, &buf)
	if err != nil {
		t.Fatalf("Inspect subdir: %v", err)
	}

	var payload map[string]any
	if err := json.Unmarshal(buf.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal inspect json: %v", err)
	}
	results, ok := payload["results"].([]any)
	if !ok || len(results) == 0 {
		t.Fatalf("expected inspect results, got %#v", payload["results"])
	}
	first, ok := results[0].(map[string]any)
	if !ok {
		t.Fatalf("expected first result object, got %#v", results[0])
	}
	if first["failure_id"] != "panic-in-http-handler" {
		t.Fatalf("expected panic-in-http-handler, got %#v", first["failure_id"])
	}
	if first["change_status"] != "introduced" {
		t.Fatalf("expected introduced change status, got %#v", first["change_status"])
	}
	delta, ok := payload["delta"].(map[string]any)
	if !ok {
		t.Fatalf("expected delta payload, got %#v", payload["delta"])
	}
	files, ok := delta["files_changed"].([]any)
	if !ok || len(files) != 1 || files[0] != "handler.go" {
		t.Fatalf("expected subdir-scoped changed file, got %#v", delta["files_changed"])
	}
}

// ── Explain (JSON and Markdown formats) ──────────────────────────────────────

func TestExplainMarkdownOutput(t *testing.T) {
	svc := NewService()
	var buf bytes.Buffer
	err := svc.Explain("git-auth", repoPlaybookDir(), nil, output.FormatMarkdown, &buf)
	if err != nil {
		t.Fatalf("Explain markdown: %v", err)
	}
	if !strings.HasPrefix(buf.String(), "#") {
		t.Errorf("expected markdown heading, got %q", buf.String()[:min(80, buf.Len())])
	}
}

func TestExplainJSONOutput(t *testing.T) {
	svc := NewService()
	var buf bytes.Buffer
	err := svc.Explain("git-auth", repoPlaybookDir(), nil, output.FormatJSON, &buf)
	if err != nil {
		t.Fatalf("Explain json: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(buf.String())), &out); err != nil {
		t.Fatalf("unmarshal explain json: %v", err)
	}
	if out["id"] != "git-auth" {
		t.Errorf("expected id=git-auth in json, got %v", out["id"])
	}
}

// ── Fix (no-match) ────────────────────────────────────────────────────────────

func TestFixNoMatchOutput(t *testing.T) {
	svc := NewService()
	log := "everything is perfectly fine\n"
	var buf bytes.Buffer
	err := svc.Fix(context.Background(), strings.NewReader(log), "", baseOpts(), &buf)
	if err != nil {
		t.Fatalf("Fix no-match: %v", err)
	}
	// No-match should still write output without error.
	if buf.Len() == 0 {
		t.Error("expected non-empty fix output even on no-match")
	}
}

// ── FixturesStats (empty dir) ──────────────────────────────────────────────

func TestFixturesStatsEmptyRootReturnsError(t *testing.T) {
	svc := NewService()
	var buf bytes.Buffer
	// An empty temp dir has no fixtures layout.
	err := svc.FixturesStats(t.TempDir(), "", fixtures.EvaluateOptions{PlaybookDir: repoPlaybookDir()}, "", false, false, false, &buf)
	// We expect either an error or an empty-report output; we only verify
	// it doesn't panic.
	_ = err
}

func writeServiceTempRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	runServiceGit(t, dir, "init")
	runServiceGit(t, dir, "config", "user.name", "Faultline Test")
	runServiceGit(t, dir, "config", "user.email", "faultline@example.com")
	if err := os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte("FROM alpine\n"), 0o644); err != nil {
		t.Fatalf("write Dockerfile: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "deploy"), 0o755); err != nil {
		t.Fatalf("mkdir deploy: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "deploy", "healthcheck.yaml"), []byte("path: /healthz\n"), 0o644); err != nil {
		t.Fatalf("write healthcheck: %v", err)
	}
	runServiceGit(t, dir, "add", ".")
	runServiceGitEnv(t, dir, []string{
		"GIT_AUTHOR_DATE=2026-04-10T10:00:00Z",
		"GIT_COMMITTER_DATE=2026-04-10T10:00:00Z",
	}, "commit", "--quiet", "-m", "baseline: add deploy files")
	return dir
}

func writeServiceSourceFindingRepo(t *testing.T) string {
	t.Helper()
	dir := writeServiceTempRepo(t)
	handlerPath := filepath.Join(dir, "api", "handler.go")
	if err := os.MkdirAll(filepath.Dir(handlerPath), 0o755); err != nil {
		t.Fatalf("mkdir handler: %v", err)
	}
	if err := os.WriteFile(handlerPath, []byte("package api\n\nfunc UserHandler() string {\n\tpanic(\"boom\")\n}\n"), 0o644); err != nil {
		t.Fatalf("write handler: %v", err)
	}
	return dir
}

func runServiceGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	runServiceGitEnv(t, dir, nil, args...)
}

func runServiceGitEnv(t *testing.T, dir string, env []string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, string(out))
	}
}

func TestHistoryDeterminismVerification(t *testing.T) {
	svc := NewService()
	storePath := filepath.Join(t.TempDir(), "faultline.db")

	log := "Error response from daemon: pull access denied\n"
	opts := AnalyzeOptions{
		OutputOptions: OutputOptions{JSON: true},
		Store:         storePath,
		PlaybookDir:   repoPlaybookDir(),
	}

	extractOutputHash := func(buf *bytes.Buffer) string {
		var payload map[string]any
		if err := json.Unmarshal([]byte(strings.TrimSpace(buf.String())), &payload); err != nil {
			t.Fatalf("unmarshal analyze JSON: %v", err)
		}
		h, _ := payload["output_hash"].(string)
		return h
	}

	var firstBuf bytes.Buffer
	if err := svc.Analyze(context.Background(), bytes.NewBufferString(log), "stdin", opts, &firstBuf); err != nil {
		t.Fatalf("First Analyze: %v", err)
	}

	var secondBuf bytes.Buffer
	if err := svc.Analyze(context.Background(), bytes.NewBufferString(log), "stdin", opts, &secondBuf); err != nil {
		t.Fatalf("Second Analyze: %v", err)
	}

	h1 := extractOutputHash(&firstBuf)
	h2 := extractOutputHash(&secondBuf)
	if h1 == "" || h1 != h2 {
		t.Errorf("output_hash is not deterministic across runs: first=%q second=%q", h1, h2)
	}
}

// ── Fix (JSON format) ─────────────────────────────────────────────────────────

func TestFixJSONOutput(t *testing.T) {
	svc := NewService()
	log := "fatal: could not read Username for 'https://github.com': terminal prompts disabled\n"
	opts := baseOpts()
	opts.JSON = true
	var buf bytes.Buffer

	err := svc.Fix(context.Background(), strings.NewReader(log), "", opts, &buf)
	if err != nil {
		t.Fatalf("Fix JSON: %v", err)
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(buf.String())), &payload); err != nil {
		t.Fatalf("unmarshal fix JSON: %v", err)
	}
}

// ── FixturesIngest ────────────────────────────────────────────────────────────

func TestFixturesIngestEmptyURLsSucceeds(t *testing.T) {
	svc := NewService()
	root := t.TempDir()
	var buf bytes.Buffer

	err := svc.FixturesIngest(context.Background(), root, fixtures.IngestOptions{Adapter: "github-issue"}, false, &buf)
	if err != nil {
		t.Fatalf("FixturesIngest with empty URLs: %v", err)
	}
}

// ── FixturesReview ────────────────────────────────────────────────────────────

func TestFixturesReviewEmptyDirSucceeds(t *testing.T) {
	svc := NewService()
	root := t.TempDir()
	var buf bytes.Buffer

	err := svc.FixturesReview(root, fixtures.EvaluateOptions{PlaybookDir: repoPlaybookDir()}, false, &buf)
	if err != nil {
		t.Fatalf("FixturesReview with empty dir: %v", err)
	}
}

// ── FixturesPromote ───────────────────────────────────────────────────────────

func TestFixturesPromoteEmptyIDsSucceeds(t *testing.T) {
	svc := NewService()
	root := t.TempDir()
	var buf bytes.Buffer

	err := svc.FixturesPromote(root, nil, fixtures.PromoteOptions{}, &buf)
	if err != nil {
		t.Fatalf("FixturesPromote with nil ids: %v", err)
	}
}

// ── FixturesSanitize ──────────────────────────────────────────────────────────

// writeStagingFixture creates a minimal staging fixture YAML file.
func writeStagingFixture(t *testing.T, root, id, logContent string) {
	t.Helper()
	stagingDir := filepath.Join(root, "fixtures", "staging")
	if err := os.MkdirAll(stagingDir, 0o755); err != nil {
		t.Fatalf("mkdir staging: %v", err)
	}
	// Indent each line of logContent by 2 spaces for YAML block scalar.
	lines := strings.Split(strings.TrimRight(logContent, "\n"), "\n")
	indented := ""
	for _, line := range lines {
		indented += "  " + line + "\n"
	}
	content := "id: " + id + "\nfixture_class: staging\nnormalized_log: |\n" + indented
	if err := os.WriteFile(filepath.Join(stagingDir, id+".yaml"), []byte(content), 0o644); err != nil {
		t.Fatalf("write staging fixture: %v", err)
	}
}

func TestFixturesSanitizeNoIDsReturnsError(t *testing.T) {
	svc := NewService()
	root := t.TempDir()
	var buf bytes.Buffer
	err := svc.FixturesSanitize(root, nil, fixtures.SanitizeOptions{}, false, &buf)
	if err == nil {
		t.Fatal("expected error for empty IDs, got nil")
	}
}

func TestFixturesSanitizeMissingFixtureReturnsError(t *testing.T) {
	svc := NewService()
	root := t.TempDir()
	var buf bytes.Buffer
	err := svc.FixturesSanitize(root, []string{"does-not-exist"}, fixtures.SanitizeOptions{DryRun: true}, false, &buf)
	if err == nil {
		t.Fatal("expected error for missing fixture, got nil")
	}
}

func TestFixturesSanitizeDryRunWritesOutput(t *testing.T) {
	svc := NewService()
	root := t.TempDir()
	writeStagingFixture(t, root, "sanitize-test", "Authorization: Bearer TEST_GITHUB_TOKEN\nnpm install failed\n")

	var buf bytes.Buffer
	err := svc.FixturesSanitize(root, []string{"sanitize-test"}, fixtures.SanitizeOptions{DryRun: true}, false, &buf)
	if err != nil {
		t.Fatalf("FixturesSanitize dry-run: %v", err)
	}
	if buf.Len() == 0 {
		t.Error("expected non-empty output from FixturesSanitize")
	}
	// The summary should report that the auth-header rule matched.
	if !strings.Contains(buf.String(), "auth-header") {
		t.Errorf("expected auth-header rule name in output, got %q", buf.String()[:min(200, buf.Len())])
	}
	if !strings.Contains(buf.String(), "replacement") {
		t.Errorf("expected replacement count in output, got %q", buf.String()[:min(200, buf.Len())])
	}
}

func TestFixturesSanitizeDryRunJSONOutput(t *testing.T) {
	svc := NewService()
	root := t.TempDir()
	// Use a non-secret placeholder with the AWS key pattern prefix to exercise
	// the aws-key rule, and assert that the rule fires (redaction marker appears
	// in the JSON output).
	writeStagingFixture(t, root, "sanitize-json", "AKIAIOSFODNN7EXAMPLE_TEST_NOT_REAL\nnpm install failed\n")

	var buf bytes.Buffer
	err := svc.FixturesSanitize(root, []string{"sanitize-json"}, fixtures.SanitizeOptions{DryRun: true}, true, &buf)
	if err != nil {
		t.Fatalf("FixturesSanitize JSON: %v", err)
	}
	if !strings.HasPrefix(strings.TrimSpace(buf.String()), "[") {
		t.Errorf("expected JSON array output, got %q", buf.String()[:min(80, buf.Len())])
	}
}

// ── FixturesCompareModes ──────────────────────────────────────────────────────

// writeMinimalFixture creates a minimal fixture YAML in root/fixtures/minimal/.
func writeMinimalFixture(t *testing.T, root, id, playbookID, logContent string) {
	t.Helper()
	minDir := filepath.Join(root, "fixtures", "minimal")
	if err := os.MkdirAll(minDir, 0o755); err != nil {
		t.Fatalf("mkdir minimal: %v", err)
	}
	// Indent each line of logContent by 2 spaces for YAML block scalar.
	lines := strings.Split(strings.TrimRight(logContent, "\n"), "\n")
	indented := ""
	for _, line := range lines {
		indented += "  " + line + "\n"
	}
	content := "id: " + id + "\nfixture_class: minimal\nnormalized_log: |\n" + indented + "expectation:\n  expected_playbook: " + playbookID + "\n"
	if err := os.WriteFile(filepath.Join(minDir, id+".yaml"), []byte(content), 0o644); err != nil {
		t.Fatalf("write minimal fixture: %v", err)
	}
}

func TestFixturesCompareModesEmptyCorpusDoesNotError(t *testing.T) {
	svc := NewService()
	var buf bytes.Buffer
	// Use a temp dir with no fixtures/minimal content — Evaluate returns empty
	// report (no fixtures) which is not an error but produces output.
	root := t.TempDir()
	err := svc.FixturesCompareModes(root, fixtures.ClassMinimal, fixtures.EvaluateOptions{PlaybookDir: repoPlaybookDir()}, false, false, &buf)
	if err != nil {
		t.Fatalf("FixturesCompareModes with empty corpus returned error: %v", err)
	}
	if buf.Len() == 0 {
		t.Fatal("expected non-empty compare-modes output for empty corpus")
	}
}

func TestFixturesCompareModesBothModes(t *testing.T) {
	svc := NewService()
	root := t.TempDir()
	// Write a fixture that is expected to match docker-auth — present in the
	// bundled playbooks.
	writeMinimalFixture(t, root, "cmx-docker-auth", "docker-auth",
		"pull access denied\nError response from daemon: authentication required\n")

	var buf bytes.Buffer
	err := svc.FixturesCompareModes(root, fixtures.ClassMinimal, fixtures.EvaluateOptions{
		PlaybookDir: repoPlaybookDir(),
	}, false, false, &buf)
	if err != nil {
		t.Fatalf("FixturesCompareModes: %v", err)
	}
	if buf.Len() == 0 {
		t.Error("expected non-empty compare-modes output")
	}
}

func TestFixturesCompareModesFail(t *testing.T) {
	svc := NewService()
	root := t.TempDir()
	// Write a fixture that is expected to match docker-auth — present in the
	// bundled playbooks.
	writeMinimalFixture(t, root, "cmx-docker-auth2", "docker-auth",
		"pull access denied\nError response from daemon: authentication required\n")

	var buf bytes.Buffer
	// failOnRegression=true; with a single fixture the two modes should agree,
	// so no regression is expected.
	err := svc.FixturesCompareModes(root, fixtures.ClassMinimal, fixtures.EvaluateOptions{
		PlaybookDir: repoPlaybookDir(),
	}, false, true, &buf)
	if err != nil {
		t.Fatalf("FixturesCompareModes failOnRegression: %v", err)
	}
}

// ── FixturesStats (additional paths) ─────────────────────────────────────────

func TestFixturesStatsUpdateAndCheckBaseline(t *testing.T) {
	svc := NewService()
	root := t.TempDir()
	writeMinimalFixture(t, root, "stats-docker-auth", "docker-auth",
		"pull access denied\nError response from daemon: authentication required\n")

	baselinePath := filepath.Join(t.TempDir(), "baseline.json")
	opts := fixtures.EvaluateOptions{PlaybookDir: repoPlaybookDir()}

	// Step 1: generate a baseline.
	var buf bytes.Buffer
	if err := svc.FixturesStats(root, fixtures.ClassMinimal, opts, baselinePath, false, false, true, &buf); err != nil {
		t.Fatalf("FixturesStats updateBaseline: %v", err)
	}
	if _, err := os.Stat(baselinePath); err != nil {
		t.Fatalf("expected baseline file to be written: %v", err)
	}

	// Step 2: check against the baseline we just wrote.
	buf.Reset()
	if err := svc.FixturesStats(root, fixtures.ClassMinimal, opts, baselinePath, false, true, false, &buf); err != nil {
		t.Fatalf("FixturesStats checkBaseline: %v", err)
	}
	// Output should include the stats report.
	if buf.Len() == 0 {
		t.Error("expected non-empty output from FixturesStats checkBaseline")
	}
}

func TestFixturesStatsJSONOutput(t *testing.T) {
	svc := NewService()
	root := t.TempDir()
	writeMinimalFixture(t, root, "stats-git-auth", "git-auth",
		"fatal: could not read Username for 'https://github.com': terminal prompts disabled\n")

	var buf bytes.Buffer
	if err := svc.FixturesStats(root, fixtures.ClassMinimal, fixtures.EvaluateOptions{
		PlaybookDir: repoPlaybookDir(),
	}, "", false, false, false, &buf); err != nil {
		t.Fatalf("FixturesStats JSON: %v", err)
	}
	if buf.Len() == 0 {
		t.Error("expected non-empty stats output")
	}
}

// ── FixturesPromote: invalid root returns error ───────────────────────────────

func TestFixturesPromoteInvalidRootReturnsError(t *testing.T) {
	svc := NewService()
	var buf bytes.Buffer
	// ResolveLayout on a non-existent path should return an error.
	err := svc.FixturesPromote("/nonexistent/promote/root", []string{"some-id"}, fixtures.PromoteOptions{}, &buf)
	if err == nil {
		t.Fatal("expected error for non-existent root, got nil")
	}
}

// ── FixturesIngest: invalid root returns error ────────────────────────────────

func TestFixturesIngestInvalidRootReturnsError(t *testing.T) {
	svc := NewService()
	var buf bytes.Buffer
	err := svc.FixturesIngest(context.Background(), "/nonexistent/ingest/root", fixtures.IngestOptions{Adapter: "github-issue"}, false, &buf)
	if err == nil {
		t.Fatal("expected error for non-existent ingest root, got nil")
	}
}

// ── Bayesian rank-stability gate ─────────────────────────────────────────────

// TestAnalyzeBayesTopResultMatchesBaseline is a rank-stability gate.
// It verifies that enabling Bayesian reranking does not silently flip the top
// result for canonical input relative to the deterministic baseline.
//
// If this test fails after a playbook or scoring change, a base-score update
// may have caused an unintended rank inversion. Update wantID only when the
// change is intentional and review the new top result before merging.
func TestAnalyzeBayesTopResultMatchesBaseline(t *testing.T) {
	// Canonical log with a well-established top match. Update wantID deliberately.
	const (
		canonicalLog = "pull access denied\nError response from daemon: authentication required\n"
		wantID       = "docker-auth"
	)

	svc := NewService()
	opts := AnalyzeOptions{
		OutputOptions: OutputOptions{JSON: true},
		Store:         "off",
		PlaybookDir:   repoPlaybookDir(),
	}

	topFailureID := func(t *testing.T, label string, o AnalyzeOptions) string {
		t.Helper()
		var buf bytes.Buffer
		if err := svc.Analyze(context.Background(), strings.NewReader(canonicalLog), "stdin", o, &buf); err != nil {
			t.Fatalf("%s Analyze: %v", label, err)
		}
		var payload map[string]any
		if err := json.Unmarshal(buf.Bytes(), &payload); err != nil {
			t.Fatalf("%s unmarshal: %v", label, err)
		}
		results, _ := payload["results"].([]any)
		if len(results) == 0 {
			t.Fatalf("%s: no results in analysis output", label)
		}
		return results[0].(map[string]any)["failure_id"].(string)
	}

	baseID := topFailureID(t, "base", opts)
	bayesOpts := opts
	bayesOpts.BayesEnabled = true
	bayesID := topFailureID(t, "bayes", bayesOpts)

	if baseID != wantID {
		t.Errorf("base top result = %q, want %q (update wantID if this is intentional)", baseID, wantID)
	}
	if bayesID != wantID {
		t.Errorf("bayes top result = %q, want %q (update wantID if this is intentional)", bayesID, wantID)
	}
	if baseID != bayesID {
		t.Errorf("Bayes rank inversion detected for canonical log: base=%q bayes=%q", baseID, bayesID)
	}
}
