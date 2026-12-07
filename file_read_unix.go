//go:build darwin || linux

package main

import (
	"os"
	"syscall"
)

// A shared flock protects against cooperating writers while allowing other
// checksum readers. Unix locks are advisory; checksumFileChanged also checks
// for changes by writers that do not take a lock.
func openChecksumFile(path string) (*os.File, error) {
	// A file can be replaced with a FIFO after enumeration. Nonblocking open
	// lets the caller reject it with fstat instead of hanging waiting for data.
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	for {
		err = syscall.Flock(int(file.Fd()), syscall.LOCK_SH|syscall.LOCK_NB)
		if err != syscall.EINTR {
			break
		}
	}
	if err != nil {
		file.Close()
		return nil, &os.PathError{Op: "lock for checksum", Path: path, Err: err}
	}
	// Closing the file releases the lock, including on read or stat errors.
	return file, nil
}

func checksumFileChanged(before, after os.FileInfo) bool {
	return before.Size() != after.Size() ||
		!before.ModTime().Equal(after.ModTime()) ||
		checksumChangeTime(before) != checksumChangeTime(after)
}
