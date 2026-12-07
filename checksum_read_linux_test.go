package main

import (
	"crypto/md5"
	"os"
	"testing"
)

func TestChecksumRejectsVirtualFileWithUnreportedContents(t *testing.T) {
	// procfs exposes this as a regular file with size zero and nonempty contents.
	// A bounded read must not silently accept the checksum of an empty string.
	const path = "/proc/version"
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() != 0 {
		t.Skip("procfs zero-size regular file is unavailable")
	}
	if data, err := os.ReadFile(path); err != nil || len(data) == 0 {
		t.Skip("procfs file has no readable contents")
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	checksum, _, err := calcOpenFileChecksum(file, md5.New())
	if err == nil || checksum != "" {
		t.Fatalf("got checksum %q, error %v; want no checksum and an error", checksum, err)
	}
}
