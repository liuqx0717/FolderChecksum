package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// Match os.Open's long absolute drive path support on Windows 7. Extended
// paths, UNC paths and paths containing .. retain their original semantics.
func checksumWindowsPath(path string) string {
	if len(path) < 248 || !filepath.IsAbs(path) {
		return path
	}
	normalized := filepath.FromSlash(path)
	if strings.HasPrefix(normalized, `\\`) {
		return path
	}
	for _, part := range strings.Split(normalized, `\`) {
		if part == ".." {
			return path
		}
	}
	return `\\?\` + filepath.Clean(normalized)
}

func openChecksumFile(path string) (*os.File, error) {
	name, err := syscall.UTF16PtrFromString(checksumWindowsPath(path))
	if err != nil {
		return nil, &os.PathError{Op: "open for checksum", Path: path, Err: err}
	}
	// Omitting FILE_SHARE_WRITE and FILE_SHARE_DELETE prevents modification,
	// truncation, replacement and deletion until this handle is closed. It also
	// rejects files already open for writing; ordinary readers can coexist.
	handle, err := syscall.CreateFile(name, syscall.GENERIC_READ,
		syscall.FILE_SHARE_READ, nil, syscall.OPEN_EXISTING,
		syscall.FILE_ATTRIBUTE_NORMAL|syscall.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open for checksum", Path: path, Err: err}
	}
	return os.NewFile(uintptr(handle), path), nil
}

func checksumFileChanged(before, after os.FileInfo) bool {
	return before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime())
}
