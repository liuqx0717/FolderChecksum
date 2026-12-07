//go:build darwin || linux

package main

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func holdChecksumWriter(t *testing.T, path string) func() {
	t.Helper()
	file, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		file.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() { file.Close() })
	return func() { file.Close() }
}

func TestChecksumReadLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, []byte("contents"), 0600); err != nil {
		t.Fatal(err)
	}
	writer, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	lock := func(operation int) error {
		return syscall.Flock(int(writer.Fd()), operation|syscall.LOCK_NB)
	}
	if err := lock(syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	if file, err := openChecksumFile(path); err == nil {
		file.Close()
		t.Fatal("checksum reader opened despite an exclusive writer lock")
	} else if !errors.Is(err, syscall.EWOULDBLOCK) {
		t.Fatalf("expected lock conflict, got %v", err)
	}
	if err := lock(syscall.LOCK_UN); err != nil {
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
	if err := lock(syscall.LOCK_EX); !errors.Is(err, syscall.EWOULDBLOCK) {
		t.Fatalf("writer lock while readers are open: %v", err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(path), "other"), []byte("write"), 0600); err != nil {
		t.Fatalf("another file must remain writable: %v", err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	if err := lock(syscall.LOCK_EX); !errors.Is(err, syscall.EWOULDBLOCK) {
		t.Fatalf("writer lock while second reader remains open: %v", err)
	}
	if err := second.Close(); err != nil {
		t.Fatal(err)
	}
	if err := lock(syscall.LOCK_EX); err != nil {
		t.Fatalf("closing checksum readers must release their locks: %v", err)
	}
}

func TestChecksumReadReleasesLockAfterCalculation(t *testing.T) {
	for _, regular := range []bool{true, false} {
		name := "regular file"
		if !regular {
			name = "directory error"
		}
		t.Run(name, func(t *testing.T) {
			path := t.TempDir()
			if regular {
				path = filepath.Join(path, "file")
				if err := os.WriteFile(path, []byte("contents"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			_, _, err := calcFileChecksum(path, checksumMD5)
			if (err == nil) != regular {
				t.Fatalf("unexpected checksum result: %v", err)
			}
			file, err := os.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
				t.Fatalf("calculation left the file locked: %v", err)
			}
		})
	}
}

func TestChecksumReadRejectsFIFO(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fifo")
	if err := syscall.Mkfifo(path, 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := calcFileChecksum(path, checksumMD5); err == nil {
		t.Fatal("FIFO was accepted as a regular file")
	}
}
