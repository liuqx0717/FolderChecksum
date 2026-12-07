//go:build darwin || linux

package main

import (
	"bytes"
	"crypto/md5"
	"crypto/sha1"
	"hash"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Mutate the file after the first chunk has been read, without depending on
// goroutine scheduling or the speed of the disk. Unix advisory locks allow a
// writer that does not participate in flock to reach this code.
type mutatingChecksumHash struct {
	hash.Hash
	mutate func() error
}

func (digest *mutatingChecksumHash) Write(data []byte) (int, error) {
	if digest.mutate != nil {
		mutate := digest.mutate
		digest.mutate = nil
		if err := mutate(); err != nil {
			return 0, err
		}
	}
	return digest.Hash.Write(data)
}

func TestCalcOpenFileChecksumRejectsConcurrentChanges(t *testing.T) {
	const size = 3 * 32 * 1024
	oldTime := time.Unix(946684800, 0)
	for _, algorithm := range []checksumAlgorithm{checksumMD5, checksumSHA1} {
		for _, operation := range []string{"same-size rewrite", "append", "truncate", "restore mtime"} {
			t.Run(string(algorithm)+"/"+operation, func(t *testing.T) {
				path := filepath.Join(t.TempDir(), "sample")
				if err := os.WriteFile(path, bytes.Repeat([]byte("a"), size), 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.Chtimes(path, oldTime, oldTime); err != nil {
					t.Fatal(err)
				}
				file, err := openChecksumFile(path)
				if err != nil {
					t.Fatal(err)
				}
				defer file.Close()
				var digest hash.Hash = md5.New()
				if algorithm == checksumSHA1 {
					digest = sha1.New()
				}
				mutated := false
				var mutationErr error
				mutate := func() error {
					mutated = true
					switch operation {
					case "same-size rewrite", "restore mtime":
						var writer *os.File
						writer, mutationErr = os.OpenFile(path, os.O_WRONLY, 0)
						if mutationErr == nil {
							_, mutationErr = writer.WriteAt(bytes.Repeat([]byte("b"), size), 0)
							if err := writer.Close(); mutationErr == nil {
								mutationErr = err
							}
						}
					case "append":
						var writer *os.File
						writer, mutationErr = os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
						if mutationErr == nil {
							_, mutationErr = writer.WriteString("appended data")
							if err := writer.Close(); mutationErr == nil {
								mutationErr = err
							}
						}
					case "truncate":
						mutationErr = os.Truncate(path, 1)
					}
					if mutationErr == nil {
						mtime := oldTime.Add(time.Second)
						if operation == "restore mtime" {
							mtime = oldTime
						}
						mutationErr = os.Chtimes(path, oldTime, mtime)
					}
					return mutationErr
				}
				checksum, _, err := calcOpenFileChecksum(file, &mutatingChecksumHash{digest, mutate})
				if !mutated || mutationErr != nil {
					t.Fatalf("mutation did not succeed: ran=%t error=%v", mutated, mutationErr)
				}
				if err == nil || checksum != "" {
					t.Fatalf("got checksum %q, error %v after %s; want no checksum and an error", checksum, err, operation)
				}
			})
		}
	}
}

type appendingChecksumHash struct {
	hash.Hash
	writer           *os.File
	bytesHashed      int
	remainingAppends int
	appendErr        error
}

func (digest *appendingChecksumHash) Write(data []byte) (int, error) {
	if digest.remainingAppends > 0 {
		digest.remainingAppends--
		if _, digest.appendErr = digest.writer.Write(data); digest.appendErr != nil {
			return 0, digest.appendErr
		}
	}
	n, err := digest.Hash.Write(data)
	digest.bytesHashed += n
	return n, err
}

func TestCalcOpenFileChecksumBoundsGrowingFileRead(t *testing.T) {
	const initialSize = 1024
	path := filepath.Join(t.TempDir(), "growing")
	if err := os.WriteFile(path, bytes.Repeat([]byte("a"), initialSize), 0600); err != nil {
		t.Fatal(err)
	}
	file, err := openChecksumFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	writer, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	// Append on every write, but stop after four appends so an unbounded
	// implementation fails the byte-count assertion instead of hanging.
	digest := &appendingChecksumHash{Hash: md5.New(), writer: writer, remainingAppends: 4}
	checksum, _, err := calcOpenFileChecksum(file, digest)
	if digest.appendErr != nil || digest.remainingAppends == 4 {
		t.Fatalf("append did not succeed: remaining=%d error=%v", digest.remainingAppends, digest.appendErr)
	}
	if digest.bytesHashed != initialSize {
		t.Fatalf("hashed %d bytes of a growing file; want only the initial %d", digest.bytesHashed, initialSize)
	}
	if err == nil || checksum != "" {
		t.Fatalf("got checksum %q, error %v after appending; want no checksum and an error", checksum, err)
	}
}
