//go:build !darwin && !linux && !windows

package main

import (
	"fmt"
	"os"
	"runtime"
)

func openChecksumFile(path string) (*os.File, error) {
	return nil, &os.PathError{Op: "open for checksum", Path: path,
		Err: fmt.Errorf("protected checksum reads are unsupported on %s", runtime.GOOS)}
}

func checksumFileChanged(before, after os.FileInfo) bool {
	return true
}
