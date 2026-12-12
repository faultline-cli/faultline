package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestInstallerVerifiesBeforePublishingAndQuotesPaths(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip(err)
	}
	if _, err := exec.LookPath("sha256sum"); err != nil {
		if _, err := exec.LookPath("shasum"); err != nil {
			t.Skip("no SHA-256 utility")
		}
	}
	root := t.TempDir()
	assets := filepath.Join(root, "assets")
	fake := filepath.Join(root, "fake-bin")
	for _, dir := range []string{assets, fake} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	stage := filepath.Join(root, "faultline_vtest_linux_amd64")
	if err := os.MkdirAll(filepath.Join(stage, "playbooks", "bundled"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, "faultline"), []byte("#!/bin/sh\nprintf '%s\\n' installed\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(assets, "faultline_vtest_linux_amd64.tar.gz")
	if err := archiveDirectory(stage, archive, time.Unix(0, 0)); err != nil {
		t.Fatal(err)
	}
	if err := writeChecksums(assets); err != nil {
		t.Fatal(err)
	}
	// Local deterministic transport; no network or credentials used by this test.
	curl := `#!/bin/sh
set -eu
url=''
out=''
while [ "$#" -gt 0 ]; do
  case "$1" in -o) out="$2"; shift 2 ;; -*) shift ;; *) url="$1"; shift ;; esac
done
cp "$ASSETS/${url##*/}" "$out"
`
	uname := `#!/bin/sh
case "$1" in -s) echo Linux ;; -m) echo x86_64 ;; *) exit 1 ;; esac
`
	for name, body := range map[string]string{"curl": curl, "uname": uname} {
		if err := os.WriteFile(filepath.Join(fake, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	prefix := filepath.Join(root, "prefix with a ' quote")
	run := func() ([]byte, error) {
		c := exec.Command("sh", "../../install.sh")
		c.Env = append(os.Environ(), "PATH="+fake+string(os.PathListSeparator)+os.Getenv("PATH"), "VERSION=vtest", "PREFIX="+prefix, "BIN_DIR="+filepath.Join(prefix, "bin"), "LIB_DIR="+filepath.Join(prefix, "lib"), "ASSETS="+assets)
		return c.CombinedOutput()
	}
	if out, err := run(); err != nil {
		t.Fatalf("install failed: %v\n%s", err, out)
	}
	wrapper := filepath.Join(prefix, "bin", "faultline")
	before, err := os.ReadFile(wrapper)
	if err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(wrapper).CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "installed" {
		t.Fatalf("wrapper quoting failed: %v %s", err, out)
	}
	if err := os.WriteFile(archive, []byte("corrupted"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := run(); err == nil || !strings.Contains(string(out), "checksum mismatch") {
		t.Fatalf("corrupted release accepted: %v %s", err, out)
	}
	after, err := os.ReadFile(wrapper)
	if err != nil || string(before) != string(after) {
		t.Fatal("failed upgrade changed active wrapper")
	}
	if out, err := exec.Command(wrapper).CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "installed" {
		t.Fatalf("previous install damaged: %v %s", err, out)
	}
}
