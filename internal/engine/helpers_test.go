package engine

import (
	"os"
	"testing"

	"faultline/internal/detectors"
	"faultline/internal/repo"
	"faultline/internal/repo/topology"
	"faultline/internal/scoring"
)

func TestChangedFilesFromChangeSet(t *testing.T) {
	cs := detectors.ChangeSet{
		ChangedFiles: map[string]detectors.FileChange{
			"z.go": {Status: "modified"},
			"a.go": {Status: "added"},
		},
	}
	files := changedFilesFromChangeSet(cs)
	if len(files) != 2 {
		t.Fatalf("expected 2 files, got %d: %v", len(files), files)
	}
	if files[0] != "a.go" || files[1] != "z.go" {
		t.Fatalf("expected sorted [a.go z.go], got %v", files)
	}
}

func TestChangedFilesFromChangeSetEmpty(t *testing.T) {
	if got := changedFilesFromChangeSet(detectors.ChangeSet{}); got != nil {
		t.Fatalf("expected nil for empty changeSet, got %v", got)
	}
}

func TestStateFromChangeSetNilWhenBothEmpty(t *testing.T) {
	if got := stateFromChangeSet("", detectors.ChangeSet{}); got != nil {
		t.Fatalf("expected nil for empty root and empty changeSet, got %#v", got)
	}
}

func TestStateFromChangeSetPopulatesFiles(t *testing.T) {
	cs := detectors.ChangeSet{
		ChangedFiles: map[string]detectors.FileChange{
			"main.go": {Status: "modified"},
		},
	}
	got := stateFromChangeSet("", cs)
	if got == nil {
		t.Fatal("expected non-nil state")
	}
	if len(got.ChangedFiles) != 1 || got.ChangedFiles[0] != "main.go" {
		t.Fatalf("unexpected changed files: %v", got.ChangedFiles)
	}
}

func TestStateFromChangeSetSetsRoot(t *testing.T) {
	got := stateFromChangeSet("/some/repo", detectors.ChangeSet{})
	if got == nil {
		t.Fatal("expected non-nil state when root is set")
	}
	if got.Root != "/some/repo" {
		t.Fatalf("expected root /some/repo, got %q", got.Root)
	}
}

func TestRecentFilesFromCommitsDedupes(t *testing.T) {
	commits := []repo.Commit{
		{Files: []string{"a.go", "b.go"}},
		{Files: []string{"b.go", "c.go"}},
	}
	files := recentFilesFromCommits(commits, 10)
	if len(files) != 3 {
		t.Fatalf("expected 3 unique files, got %v", files)
	}
}

func TestRecentFilesFromCommitsRespectsMax(t *testing.T) {
	commits := []repo.Commit{
		{Files: []string{"a.go", "b.go", "c.go"}},
	}
	files := recentFilesFromCommits(commits, 2)
	if len(files) != 2 {
		t.Fatalf("expected max 2 files, got %v", files)
	}
}

func TestHotspotDirsFromSignals(t *testing.T) {
	sigs := repo.Signals{
		HotspotDirs: []repo.DirChurn{
			{Dir: "pkg/service"},
			{Dir: "internal/handler"},
			{Dir: ""},
		},
	}
	dirs := hotspotDirsFromSignals(sigs, 2)
	if len(dirs) != 2 {
		t.Fatalf("expected 2 dirs (skipping empty), got %v", dirs)
	}
	if dirs[0] != "pkg/service" {
		t.Errorf("expected first dir pkg/service, got %q", dirs[0])
	}
}

func TestHotfixSignalsFromSignals(t *testing.T) {
	sigs := repo.Signals{
		HotfixCommits: []repo.Commit{
			{Subject: "hotfix: fix critical login bug"},
			{Subject: "hotfix: revert auth change"},
		},
	}
	hints := hotfixSignalsFromSignals(sigs, 1)
	if len(hints) != 1 {
		t.Fatalf("expected 1 hint (respecting max), got %v", hints)
	}
	if hints[0] != "hotfix: fix critical login bug" {
		t.Errorf("expected first hotfix subject, got %q", hints[0])
	}
}

func TestDriftSignalsFromSignals(t *testing.T) {
	sigs := repo.Signals{
		RevertCommits: []repo.Commit{
			{Subject: "Revert auth changes"},
		},
		RepeatedDirs: []repo.DirChurn{
			{Dir: "pkg/config"},
		},
	}
	hints := driftSignalsFromSignals(sigs, 5)
	if len(hints) != 2 {
		t.Fatalf("expected 2 drift hints (1 revert + 1 repeated dir), got %v", hints)
	}
}

func TestToModelTopologySignals(t *testing.T) {
	active := []string{
		topology.SignalBoundaryCrossed,
		topology.SignalUpstreamChanged,
		topology.SignalOwnershipMismatch,
		topology.SignalFailureClustered,
	}
	ts := toModelTopologySignals(active)
	if ts == nil {
		t.Fatal("expected non-nil topology signals")
	}
	if !ts.BoundaryCrossed {
		t.Error("expected BoundaryCrossed = true")
	}
	if !ts.UpstreamChanged {
		t.Error("expected UpstreamChanged = true")
	}
	if !ts.OwnershipMismatch {
		t.Error("expected OwnershipMismatch = true")
	}
	if !ts.FailureClustered {
		t.Error("expected FailureClustered = true")
	}
	if len(ts.ActiveSignals) != len(active) {
		t.Errorf("expected %d active signals, got %d", len(active), len(ts.ActiveSignals))
	}
}

func TestToModelTopologySignalsEmpty(t *testing.T) {
	ts := toModelTopologySignals(nil)
	if ts == nil {
		t.Fatal("expected non-nil topology signals for nil input")
	}
	if ts.BoundaryCrossed || ts.UpstreamChanged || ts.OwnershipMismatch || ts.FailureClustered {
		t.Error("expected all boolean signals false for nil input")
	}
}

func requireExtraPack(t *testing.T) string {
	t.Helper()

	for _, path := range []string{
		"../../playbooks/packs/extra-local",
		"../../../faultline-extra-pack",
	} {
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	t.Skip("extra pack repository is not available locally")
	return ""
}

// ── snapshotContext ───────────────────────────────────────────────────────────

func TestSnapshotContextNilReturnsNil(t *testing.T) {
	if got := snapshotContext(nil); got != nil {
		t.Fatalf("expected nil for nil snapshot, got %#v", got)
	}
}

func TestSnapshotContextEmptyRootReturnsNil(t *testing.T) {
	// A snapshot with an empty root is treated as "not available".
	snap := &repoSnapshot{}
	if got := snapshotContext(snap); got != nil {
		t.Fatalf("expected nil for empty-root snapshot, got %#v", got)
	}
}

func TestSnapshotContextWithRoot(t *testing.T) {
	snap := &repoSnapshot{
		root: "/some/repo",
		commits: []repo.Commit{
			{Hash: "abc123", Subject: "first commit", Files: []string{"main.go"}},
			{Hash: "def456", Subject: "second commit", Files: []string{"api.go"}},
		},
		signals: repo.Signals{
			HotspotDirs: []repo.DirChurn{{Dir: "pkg"}},
		},
		state: &scoring.RepoState{
			Root: "/some/repo",
		},
	}
	ctx := snapshotContext(snap)
	if ctx == nil {
		t.Fatal("expected non-nil context for snapshot with root")
	}
	if ctx.RepoRoot != "/some/repo" {
		t.Errorf("RepoRoot = %q, want %q", ctx.RepoRoot, "/some/repo")
	}
	if len(ctx.RecentFiles) == 0 {
		t.Error("expected RecentFiles to be populated from commits")
	}
	if len(ctx.RelatedCommits) == 0 {
		t.Error("expected RelatedCommits to be populated from commits")
	}
}

func TestSnapshotContextTopologySignals(t *testing.T) {
	snap := &repoSnapshot{
		root: "/repo",
		state: &scoring.RepoState{
			Root:            "/repo",
			TopologySignals: []string{topology.SignalBoundaryCrossed},
		},
	}
	ctx := snapshotContext(snap)
	if ctx == nil {
		t.Fatal("expected non-nil context")
	}
	if ctx.Topology == nil {
		t.Fatal("expected non-nil topology signals")
	}
	if !ctx.Topology.BoundaryCrossed {
		t.Error("expected BoundaryCrossed = true")
	}
}

func TestSnapshotContextCommitLimit(t *testing.T) {
	// snapshotContext caps related commits at 5.
	commits := make([]repo.Commit, 10)
	for i := range commits {
		commits[i] = repo.Commit{Hash: "abc", Subject: "commit", Files: []string{"f.go"}}
	}
	snap := &repoSnapshot{
		root:    "/repo",
		commits: commits,
		state:   &scoring.RepoState{Root: "/repo"},
	}
	ctx := snapshotContext(snap)
	if ctx == nil {
		t.Fatal("expected non-nil context")
	}
	if len(ctx.RelatedCommits) > 5 {
		t.Errorf("expected at most 5 related commits, got %d", len(ctx.RelatedCommits))
	}
}
