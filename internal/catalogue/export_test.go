package catalogue

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const exportParent = `id: parent
title: Parent
category: build
severity: high
summary: Parent summary.
diagnosis: Parent diagnosis.
fix: Parent fix.
validation: Parent validation.
match:
  any: [parent signal]
`

func TestExportResolvedInheritanceAndReplacement(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "source")
	out := filepath.Join(root, "output")
	if err := os.Mkdir(src, 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(src, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("parent.yml", exportParent)
	write("child.yaml", "id: child\nextends: parent\ntitle: Child\n")
	opts := ExportOptions{SrcDir: src, OutDir: out, SourceCommit: "test", GeneratedAt: "2026-01-01T00:00:00Z"}
	if err := Export(opts); err != nil {
		t.Fatal(err)
	}
	if err := ValidateDirectory(out); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(out, "catalogue.json"))
	if err != nil {
		t.Fatal(err)
	}
	var entries []Entry
	if err := json.Unmarshal(data, &entries); err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Category != "build" || e.Description != "Parent summary." || len(e.Signals) != 1 {
			t.Fatalf("inheritance not resolved: %#v", e)
		}
	}
	if err := Export(opts); err != nil {
		t.Fatal(err)
	}
	again, err := os.ReadFile(filepath.Join(out, "catalogue.json"))
	if err != nil || string(data) != string(again) {
		t.Fatal("repeated export differs")
	}
	if err := os.Remove(filepath.Join(src, "child.yaml")); err != nil {
		t.Fatal(err)
	}
	if err := Export(opts); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "failures", "child.md")); !os.IsNotExist(err) {
		t.Fatal("obsolete page survived replacement")
	}
	if err := ValidateDirectory(out); err != nil {
		t.Fatal(err)
	}
}

func TestExportDoesNotDeleteUnownedOutput(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "source")
	out := filepath.Join(root, "output")
	if err := os.Mkdir(src, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(out, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "parent.yaml"), []byte(exportParent), 0o600); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(out, "important.txt")
	if err := os.WriteFile(keep, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Export(ExportOptions{SrcDir: src, OutDir: out}); err == nil {
		t.Fatal("unowned directory accepted")
	}
	if b, err := os.ReadFile(keep); err != nil || string(b) != "keep" {
		t.Fatal("user file removed")
	}
	for _, dest := range []string{src, root, filepath.Join(src, "nested")} {
		if err := Export(ExportOptions{SrcDir: src, OutDir: dest}); err == nil {
			t.Fatalf("overlapping output accepted: %s", dest)
		}
	}
}

func TestExportValidationFailurePreservesPreviousOutput(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "source")
	out := filepath.Join(root, "output")
	if err := os.Mkdir(src, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(src, "parent.yaml")
	if err := os.WriteFile(path, []byte(exportParent), 0o600); err != nil {
		t.Fatal(err)
	}
	opts := ExportOptions{SrcDir: src, OutDir: out}
	if err := Export(opts); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(out, "catalogue.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("id: broken\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Export(opts); err == nil {
		t.Fatal("invalid playbook accepted")
	}
	after, err := os.ReadFile(filepath.Join(out, "catalogue.json"))
	if err != nil || string(before) != string(after) {
		t.Fatal("failed generation damaged previous output")
	}
}

func TestCatalogueValidatorRejectsExtraPathsAndSymlinks(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "source")
	out := filepath.Join(root, "output")
	if err := os.Mkdir(src, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "parent.yaml"), []byte(exportParent), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Export(ExportOptions{SrcDir: src, OutDir: out}); err != nil {
		t.Fatal(err)
	}
	extra := filepath.Join(out, "failures", "stale.md")
	if err := os.WriteFile(extra, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ValidateDirectory(out); err == nil || !strings.Contains(err.Error(), "unexpected") {
		t.Fatalf("extra page accepted: %v", err)
	}
	if err := os.Remove(extra); err != nil {
		t.Fatal(err)
	}
	page := filepath.Join(out, "failures", "parent.md")
	saved := filepath.Join(root, "saved.md")
	if err := os.Rename(page, saved); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(saved, page); err != nil {
		t.Skip(err)
	}
	if err := ValidateDirectory(out); err == nil {
		t.Fatal("symlink accepted")
	}
}
