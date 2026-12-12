package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestDiagnosisDefaultsAndHistoryFlagAcrossCommands(t *testing.T) {
	pbs, err := filepath.Abs("../../playbooks/bundled")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv(storeEnv, "")
	dir := t.TempDir()
	t.Chdir(dir)
	log := filepath.Join(dir, "build.log")
	if err := os.WriteFile(log, []byte("/bin/sh: audit-tool: command not found\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) map[string]any {
		t.Helper()
		root := NewRootCommand("test")
		var out bytes.Buffer
		root.SetOut(&out)
		root.SetErr(&out)
		root.SetArgs(args)
		if err := root.Execute(); err != nil {
			t.Fatalf("%v: %v (%s)", args, err, out.String())
		}
		var d map[string]any
		if err := json.Unmarshal(out.Bytes(), &d); err != nil {
			t.Fatal(err)
		}
		return d
	}
	base := []string{log, "--playbooks", pbs, "--git=false"}
	analyze := run(append([]string{"analyze"}, append(append([]string{}, base...), "--json")...)...)
	winner := analyze["results"].([]any)[0].(map[string]any)["failure_id"]
	for _, name := range []string{"analyze", "workflow", "fix", "batch"} {
		t.Run(name, func(t *testing.T) {
			root := NewRootCommand("test")
			cmd, _, err := root.Find([]string{name})
			if err != nil {
				t.Fatal(err)
			}
			for _, flag := range []string{"git", "bayes"} {
				if cmd.Flags().Lookup(flag).DefValue != "true" {
					t.Fatalf("%s default differs", flag)
				}
			}
			args := append([]string{name}, base...)
			if name == "fix" {
				args = append(args, "--format", "json")
			} else {
				args = append(args, "--json")
			}
			args = append(args, "--history")
			d := run(args...)
			switch name {
			case "workflow":
				a := d["artifact"].(map[string]any)
				if a["matched_playbook"].(map[string]any)["id"] != winner {
					t.Fatal("workflow diagnosis differs")
				}
				if a["history_context"].(map[string]any)["occurrence_count"].(float64) < 1 {
					t.Fatal("workflow history flag ineffective")
				}
			case "batch":
				entry := d["entries"].([]any)[0].(map[string]any)
				if entry["failure_id"] != winner {
					t.Fatal("batch diagnosis differs")
				}
				if entry["history"].(map[string]any)["occurrence_count"].(float64) < 1 {
					t.Fatal("batch history flag ineffective")
				}
			default:
				r := d["results"].([]any)[0].(map[string]any)
				if r["failure_id"] != winner || r["occurrence_count"].(float64) < 1 {
					t.Fatal("diagnosis/history differs")
				}
			}
		})
	}
	// Explicit disable always overrides an enabling history flag.
	d := run("workflow", log, "--playbooks", pbs, "--git=false", "--json", "--history", "--no-store")
	h := d["artifact"].(map[string]any)["history_context"].(map[string]any)
	if _, ok := h["occurrence_count"]; ok {
		t.Fatal("disabled history leaked recurrence")
	}
	report := run("report", "--json")
	if report["failures"].([]any)[0].(map[string]any)["count"].(float64) != 2 {
		t.Fatal("read-only fix/workflow/batch recorded extra runs")
	}
}
