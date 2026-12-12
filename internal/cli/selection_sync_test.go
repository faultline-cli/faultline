package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"faultline/internal/model"
	"faultline/internal/teams"
)

func TestSelectedDiagnosisIsTheArtifactActuallySynced(t *testing.T) {
	log := filepath.Join(t.TempDir(), "build.log")
	if err := os.WriteFile(log, []byte("npm ERR! code ECONNREFUSED\nnpm ERR! connect ECONNREFUSED 127.0.0.1:5432\n/bin/sh: docker: command not found\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	root := NewRootCommand("test")
	var analysis bytes.Buffer
	root.SetOut(&analysis)
	root.SetArgs([]string{"analyze", log, "--playbooks", "../../playbooks/bundled", "--json", "--select", "2", "--git=false", "--no-store"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		Results []struct {
			ID string `json:"failure_id"`
		} `json:"results"`
		Fingerprint string `json:"fingerprint"`
	}
	if err := json.Unmarshal(analysis.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	if len(envelope.Results) != 1 {
		t.Fatal("expected selected diagnosis")
	}
	received := make(chan model.FailureArtifact, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req teams.SyncRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
		}
		var got model.FailureArtifact
		if err := json.Unmarshal(req.Artifact, &got); err != nil {
			t.Error(err)
		}
		received <- got
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"test","is_new":true,"schema_version":"failure_artifact.v1"}`))
	}))
	defer server.Close()
	t.Setenv("FAULTLINE_TOKEN", "ft_audit")
	t.Setenv("FAULTLINE_API_URL", server.URL)
	t.Setenv("FAULTLINE_PROJECT", "audit-project")
	root = NewRootCommand("test")
	root.SetIn(bytes.NewReader(analysis.Bytes()))
	root.SetOut(&bytes.Buffer{})
	root.SetArgs([]string{"sync"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	got := <-received
	if got.MatchedPlaybook == nil || got.MatchedPlaybook.ID != envelope.Results[0].ID || got.Fingerprint != envelope.Fingerprint {
		t.Fatalf("sync contradicts selected result: %#v", got)
	}
}
