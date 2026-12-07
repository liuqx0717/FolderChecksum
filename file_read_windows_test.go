package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func holdChecksumWriter(t *testing.T, path string) func() {
	t.Helper()
	file, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { file.Close() })
	return func() { file.Close() }
}

func TestChecksumReadSharing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, []byte("contents"), 0600); err != nil {
		t.Fatal(err)
	}
	writer, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	const sharingViolation = syscall.Errno(32)
	if file, err := openChecksumFile(path); err == nil {
		file.Close()
		writer.Close()
		t.Fatal("checksum reader opened despite an existing writer")
	} else if !errors.Is(err, sharingViolation) {
		writer.Close()
		t.Fatalf("expected sharing conflict, got %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	first, err := openChecksumFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := openChecksumFile(path)
	if err != nil {
		t.Fatalf("shared checksum readers should coexist: %v", err)
	}
	defer second.Close()
	if err := os.WriteFile(path, []byte("changed"), 0600); !errors.Is(err, sharingViolation) {
		t.Fatalf("write while checksum reader is open: %v", err)
	}
	if err := os.Remove(path); !errors.Is(err, sharingViolation) {
		t.Fatalf("delete while checksum reader is open: %v", err)
	}
	if err := os.Rename(path, path+".renamed"); !errors.Is(err, sharingViolation) {
		t.Fatalf("rename while checksum reader is open: %v", err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(path), "other"), []byte("write"), 0600); err != nil {
		t.Fatalf("another file must remain writable: %v", err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("changed"), 0600); !errors.Is(err, sharingViolation) {
		t.Fatalf("write while second checksum reader remains open: %v", err)
	}
	if err := second.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("changed"), 0600); err != nil {
		t.Fatalf("closing checksum readers must permit writes: %v", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatalf("closing checksum readers must permit deletes: %v", err)
	}
}

func TestChecksumReadLongPath(t *testing.T) {
	dir := filepath.Join(t.TempDir(), strings.Repeat("long-directory-", 7), strings.Repeat("long-directory-", 7), strings.Repeat("long-directory-", 7))
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "file")
	if err := os.WriteFile(path, []byte("contents"), 0600); err != nil {
		t.Fatal(err)
	}
	file, err := openChecksumFile(path)
	if err != nil {
		t.Fatalf("open long path: %v", err)
	}
	file.Close()
}

func TestChecksumWindowsPath(t *testing.T) {
	long := strings.Repeat(`folder\`, 40) + "file"
	for _, tt := range []struct {
		path string
		want string
	}{
		{`C:\short\file`, `C:\short\file`},
		{`C:\` + long, `\\?\C:\` + long},
		{`C:/` + strings.ReplaceAll(long, `\`, `/`), `\\?\C:\` + long},
		{`\\server\share\` + long, `\\server\share\` + long},
		{`//server/share/` + long, `//server/share/` + long},
		{`\\?\C:\` + long, `\\?\C:\` + long},
		{`\\?\UNC\server\share\` + long, `\\?\UNC\server\share\` + long},
		{long, long},
		{`C:\..\` + long, `C:\..\` + long},
	} {
		if got := checksumWindowsPath(tt.path); got != tt.want {
			t.Errorf("checksumWindowsPath(%q) = %q, want %q", tt.path, got, tt.want)
		}
	}
}
