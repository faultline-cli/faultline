package store

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestDirectoryScopesDoNotUseLegacyGlobalStore(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	legacy := filepath.Join(home, ".faultline", "store.db")
	if err := os.MkdirAll(filepath.Dir(legacy), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacy, []byte("legacy remains untouched"), 0o600); err != nil {
		t.Fatal(err)
	}
	a, b := t.TempDir(), t.TempDir()
	pa, err := DefaultPathForDirectory(a)
	if err != nil {
		t.Fatal(err)
	}
	pb, err := DefaultPathForDirectory(b)
	if err != nil {
		t.Fatal(err)
	}
	if pa == pb || pa == legacy || pb == legacy {
		t.Fatal("unrelated directory scopes merged")
	}
	st, info, err := OpenBestEffort(Config{ScopeDir: a, Strict: true})
	if err != nil {
		t.Fatal(err)
	}
	st.Close()
	if info.Path != pa {
		t.Fatalf("default path mismatch: %s %s", info.Path, pa)
	}
	got, err := os.ReadFile(legacy)
	if err != nil || !bytes.Equal(got, []byte("legacy remains untouched")) {
		t.Fatal("legacy global database changed")
	}
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(a, alias); err != nil {
		t.Skip(err)
	}
	linked, err := DefaultPathForDirectory(alias)
	if err != nil || linked != pa {
		t.Fatalf("symlink split scope: %s %v", linked, err)
	}
}

func TestSQLitePermissionsAndConnectionSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "store.db")
	st, _, err := OpenBestEffort(Config{Path: path, Strict: true})
	if err != nil {
		t.Fatal(err)
	}
	st.Close()
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	st, _, err = OpenBestEffort(Config{Path: path, Strict: true})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("evidence database readable by others: %o", info.Mode().Perm())
	}
	s := st.(*sqliteStore)
	if s.db.Stats().MaxOpenConnections != 1 {
		t.Fatal("connection-local settings are not guaranteed")
	}
	var enabled int
	if err := s.db.QueryRowContext(context.Background(), "PRAGMA foreign_keys").Scan(&enabled); err != nil || enabled != 1 {
		t.Fatalf("foreign keys disabled: %d %v", enabled, err)
	}
}
