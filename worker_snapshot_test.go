package main

import (
	"crypto/md5"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

func TestFileCheckWorkerUsesSizeFromChecksumRead(t *testing.T) {
	const contents = "modified after traversal"
	checksum := fmt.Sprintf("%x", md5.Sum([]byte(contents)))
	for _, tt := range []struct {
		name          string
		stored        *fileRow
		walkSize      int64
		update        bool
		wantOperation string
		wantOutput    string
	}{
		{"new file", nil, 3, true, "I", "new: sample\n"},
		{"changed size at traversal", &fileRow{path: "sample", size: 2, checksum: "old"}, 3, true, "U", "changed: sample\n"},
		{"same size at traversal", &fileRow{path: "sample", size: 3, checksum: "old"}, 3, true, "U", "changed: sample\n"},
		{"compare without updating", &fileRow{path: "sample", size: 3, checksum: "old"}, 3, false, "M", "changed: sample\n"},
		{"traversal size changed back before read", &fileRow{path: "sample", size: int64(len(contents)), checksum: checksum}, 3, true, "M", ""},
		// Matching hashes must not conceal the different size observed during
		// hashing, even if the saved record has an inconsistent size.
		{"matching hash with different size", &fileRow{path: "sample", size: 3, checksum: checksum}, 3, true, "U", "changed: sample\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rootDir := t.TempDir()
			if err := os.WriteFile(filepath.Join(rootDir, "sample"), []byte(contents), 0600); err != nil {
				t.Fatal(err)
			}
			db := prepareTestDb(t)
			defer db.Close()
			var rows []fileRow
			if tt.stored != nil {
				rows = append(rows, *tt.stored)
			}
			clearAndInsertRowsToFiles(t, db, rows)
			cfg := config{
				db:        db,
				excludeRe: regexp.MustCompile(`^$`),
				includeRe: regexp.MustCompile(`^$`),
				rootDir:   rootDir,
				checksum:  checksumMD5,
				update:    tt.update,
			}
			want := []dbUpdateMsg{{tt.wantOperation, fileInfo{"sample", int64(len(contents)), checksum}}}
			fileCheckWorkerRunTests(t, &cfg, []fileCheckMsg{{"sample", tt.walkSize}}, want, tt.wantOutput)
		})
	}
}
