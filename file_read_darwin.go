package main

import (
	"os"
	"syscall"
)

func checksumChangeTime(info os.FileInfo) syscall.Timespec {
	return info.Sys().(*syscall.Stat_t).Ctimespec
}
