//go:build darwin || linux || windows

package main

import (
	"crypto/md5"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestChecksumCLILockConflictDoesNotCommit(t *testing.T) {
	const oldChecksum = "00000000000000000000000000000000"
	root, dbPath := checksumCLISeed(t, oldChecksum)
	// A single worker processes this new file before reaching the locked file,
	// so a failed scan must also roll back updates queued earlier in the scan.
	if err := os.WriteFile(filepath.Join(root, "aaa.txt"), []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	release := holdChecksumWriter(t, filepath.Join(root, "sample.txt"))
	args := []string{"-checksum", "md5", "-update", "-j", "1", "-dbfile", dbPath, root}
	_, stderr, err := runChecksumCLI(t, args...)
	if err == nil || !strings.Contains(stderr, "open protected file") {
		t.Fatalf("expected checksum lock failure: err=%v stderr=%s", err, stderr)
	}
	if got := checksumCLIStored(t, dbPath); got != oldChecksum {
		t.Fatalf("failed scan changed saved checksum to %s", got)
	}
	db := mustOpenDb(dbPath)
	var count int
	err = db.QueryRow("SELECT count(*) FROM files").Scan(&count)
	db.Close()
	if err != nil || count != 1 {
		t.Fatalf("failed scan committed an earlier update: count=%d err=%v", count, err)
	}
	release()
	if _, stderr, err := runChecksumCLI(t, args...); err != nil {
		t.Fatalf("retry after releasing writer failed: %v\n%s", err, stderr)
	}
	want := fmt.Sprintf("%x", md5.Sum([]byte("sample contents\n")))
	if got := checksumCLIStored(t, dbPath); got != want {
		t.Fatalf("retry saved checksum %s, want %s", got, want)
	}
}
