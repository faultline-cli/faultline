package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestArchiveReproducibleMetadata(t *testing.T) {
	root := t.TempDir()
	epoch := time.Unix(1234567890, 0).UTC()
	var archives [][]byte
	for i := 0; i < 2; i++ {
		base := filepath.Join(root, []string{"first", "second"}[i])
		src := filepath.Join(base, "faultline_vtest_linux_amd64")
		if err := os.MkdirAll(filepath.Join(src, "playbooks"), 0o700); err != nil {
			t.Fatal(err)
		}
		for name, mode := range map[string]os.FileMode{"faultline": 0o755, "playbooks/rule.yaml": 0o600} {
			p := filepath.Join(src, name)
			if err := os.WriteFile(p, []byte(name), mode); err != nil {
				t.Fatal(err)
			}
			ts := epoch.Add(time.Duration(i+1) * time.Hour)
			if err := os.Chtimes(p, ts, ts); err != nil {
				t.Fatal(err)
			}
		}
		out := filepath.Join(base, "release.tar.gz")
		if err := archiveDirectory(src, out, epoch); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		archives = append(archives, data)
	}
	if !bytes.Equal(archives[0], archives[1]) {
		t.Fatal("archives differ with identical contents and different staging metadata")
	}
	gz, err := gzip.NewReader(bytes.NewReader(archives[0]))
	if err != nil {
		t.Fatal(err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if h.Uid != 0 || h.Gid != 0 || h.Uname != "" || h.Gname != "" || !h.ModTime.Equal(epoch) {
			t.Fatalf("unstable metadata: %#v", h)
		}
	}
}

func TestArchiveRejectsSymlinks(t *testing.T) {
	src := t.TempDir()
	if err := os.Symlink("missing", filepath.Join(src, "link")); err != nil {
		t.Skip(err)
	}
	out := filepath.Join(t.TempDir(), "bad.tar.gz")
	if err := archiveDirectory(src, out, time.Unix(0, 0)); err == nil {
		t.Fatal("expected symlink rejection")
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("failed archive left behind")
	}
}

func TestChecksumsDeterministic(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"b.tar.gz", "a.tar.gz"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("abc"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := writeChecksums(dir); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "SHA256SUMS"))
	if err != nil {
		t.Fatal(err)
	}
	want := "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad  a.tar.gz\nba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad  b.tar.gz\n"
	if string(data) != want || strings.Contains(string(data), dir) {
		t.Fatalf("bad checksums: %s", data)
	}
}
