package app

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"faultline/internal/artifact"
	"faultline/internal/engine"
	"faultline/internal/model"
	"faultline/internal/output"
	"faultline/internal/store"
)

func TestSelectedDiagnosisRebuildsArtifactForSync(t *testing.T) {
	a := artifact.Sync(&model.Analysis{
		Fingerprint: "old", OutputHash: "old-hash", RepoContext: &model.RepoContext{RepoRoot: "/original"}, Delta: &model.Delta{},
		Results: []model.Result{
			{Playbook: model.Playbook{ID: "original"}, Evidence: []string{"original evidence"}},
			{Playbook: model.Playbook{ID: "selected", Fix: "1. Selected fix"}, Evidence: []string{"selected evidence"}},
		},
	})
	selected, err := selectAnalysisResults(a, AnalyzeOptions{OutputOptions: OutputOptions{Select: 2}})
	if err != nil {
		t.Fatal(err)
	}
	if selected.Artifact.MatchedPlaybook.ID != "selected" || selected.Fingerprint != engine.Fingerprint(a.Results[1]) {
		t.Fatalf("incoherent selection: %#v", selected)
	}
	if selected.RepoContext != nil || selected.Delta != nil || selected.Differential != nil {
		t.Fatal("old winner context retained")
	}
	if selected.OutputHash == "" || selected.OutputHash == a.OutputHash {
		t.Fatal("selection hash not rebuilt")
	}
	if a.Artifact.MatchedPlaybook.ID != "original" || len(a.Results) != 2 {
		t.Fatal("original analysis mutated")
	}
	data, err := output.FormatAnalysisJSON(selected, 1)
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		Artifact json.RawMessage `json:"artifact"`
	}
	if err := json.Unmarshal([]byte(data), &envelope); err != nil {
		t.Fatal(err)
	}
	var synced model.FailureArtifact
	if err := json.Unmarshal(envelope.Artifact, &synced); err != nil {
		t.Fatal(err)
	}
	if synced.MatchedPlaybook.ID != "selected" || synced.Fingerprint != selected.Fingerprint {
		t.Fatal("sync artifact differs from selected result")
	}
}

func TestDefaultHistoryIsRepositoryScoped(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	root := t.TempDir()
	pbs, err := filepath.Abs(repoPlaybookDir())
	if err != nil {
		t.Fatal(err)
	}
	opts := AnalyzeOptions{PlaybookDir: pbs, Store: "auto", OutputOptions: OutputOptions{JSON: true}}
	paths := map[string]string{}
	for _, name := range []string{"a", "b"} {
		dir := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o700); err != nil {
			t.Fatal(err)
		}
		opts.RepoPath = dir
		if err := NewService().Analyze(context.Background(), bytes.NewBufferString("/bin/sh: audit-tool: command not found\n"), "stdin", opts, &bytes.Buffer{}); err != nil {
			t.Fatal(err)
		}
		path, err := store.DefaultPathForDirectory(dir)
		if err != nil {
			t.Fatal(err)
		}
		paths[name] = path
		st, _, err := store.OpenBestEffort(store.Config{ScopeDir: dir, Strict: true})
		if err != nil {
			t.Fatal(err)
		}
		rows, err := st.ListFailureReports(context.Background(), 0)
		st.Close()
		if err != nil || len(rows) != 1 || rows[0].Count != 1 {
			t.Fatalf("cross-repository history: %#v, %v", rows, err)
		}
	}
	if paths["a"] == paths["b"] {
		t.Fatal("repositories share default store")
	}
	nested := filepath.Join(root, "a", "nested")
	if err := os.Mkdir(nested, 0o700); err != nil {
		t.Fatal(err)
	}
	path, err := store.DefaultPathForDirectory(nested)
	if err != nil || path != paths["a"] {
		t.Fatalf("nested directory split repository history: %q %v", path, err)
	}
}

func TestStoreRollbackOnArtifactMarshalFailure(t *testing.T) {
	st, _, err := store.OpenBestEffort(store.Config{Path: filepath.Join(t.TempDir(), "store.db"), Strict: true})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	handle, err := st.BeginRun(ctx, store.BeginRunParams{})
	if err != nil {
		t.Fatal(err)
	}
	err = st.CompleteRun(ctx, handle, store.CompleteRunParams{Analysis: &model.Analysis{Artifact: &model.FailureArtifact{Confidence: math.NaN()}}})
	if err == nil {
		t.Fatal("expected marshal error")
	}
	if _, err := st.BeginRun(ctx, store.BeginRunParams{}); err != nil {
		t.Fatalf("transaction leaked connection: %v", err)
	}
}
