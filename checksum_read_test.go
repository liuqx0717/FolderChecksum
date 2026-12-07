package main

import (
	"crypto/md5"
	"errors"
	"fmt"
	"hash"
	"os"
	"path/filepath"
	"testing"
)

func TestCalcFileChecksumErrors(t *testing.T) {
	rootDir := t.TempDir()
	for _, tt := range []struct {
		name      string
		path      string
		algorithm checksumAlgorithm
	}{
		{"missing file", filepath.Join(rootDir, "missing"), checksumMD5},
		{"directory", rootDir, checksumSHA1},
		{"unknown algorithm", rootDir, checksumAlgorithm("unknown")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			checksum, _, err := calcFileChecksum(tt.path, tt.algorithm)
			if err == nil || checksum != "" {
				t.Fatalf("got checksum %q, error %v; want no checksum and an error", checksum, err)
			}
		})
	}
}

// A hashing error must not expose a digest of the partial data already read.
func TestCalcOpenFileChecksumReadErrors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample")
	if err := os.WriteFile(path, []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name   string
		flags  int
		offset int64
	}{
		{"write-only handle", os.O_WRONLY, 0},
		{"incomplete read", os.O_RDONLY, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			file, err := os.OpenFile(path, tt.flags, 0)
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			if _, err := file.Seek(tt.offset, 0); err != nil {
				t.Fatal(err)
			}
			checksum, _, err := calcOpenFileChecksum(file, md5.New())
			if err == nil || checksum != "" {
				t.Fatalf("got checksum %q, error %v; want no checksum and an error", checksum, err)
			}
		})
	}
}

type failingChecksumHash struct {
	hash.Hash
	err error
}

func (digest failingChecksumHash) Write([]byte) (int, error) {
	return 0, digest.err
}

func TestCalcOpenFileChecksumCopyError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample")
	if err := os.WriteFile(path, []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}
	file, err := openChecksumFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	wantErr := errors.New("test copy error")
	checksum, _, err := calcOpenFileChecksum(file, failingChecksumHash{md5.New(), wantErr})
	if !errors.Is(err, wantErr) || checksum != "" {
		t.Fatalf("got checksum %q, error %v; want no checksum and %v", checksum, err, wantErr)
	}
}

func TestChecksumAllowsModificationAfterRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample")
	if err := os.WriteFile(path, []byte("before"), 0600); err != nil {
		t.Fatal(err)
	}
	first, _, err := calcFileChecksum(path, checksumMD5)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("after"), 0600); err != nil {
		t.Fatal(err)
	}
	second, n, err := calcFileChecksum(path, checksumMD5)
	want := fmt.Sprintf("%x", md5.Sum([]byte("after")))
	if err != nil || second != want || n != 5 || first == second {
		t.Fatalf("next checksum=%q bytes=%d error=%v, first=%q; want %q", second, n, err, first, want)
	}
}
