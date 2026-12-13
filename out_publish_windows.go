package main

import (
	"strings"
	"syscall"
)

// The fully qualified working root can be a long local or UNC path.
func outWindowsPath(path string) (*uint16, error) {
	if !strings.HasPrefix(path, "\\\\?\\") && !strings.HasPrefix(path, "\\\\.\\") {
		if strings.HasPrefix(path, "\\\\") {
			path = "\\\\?\\UNC\\" + path[2:]
		} else {
			path = "\\\\?\\" + path
		}
	}
	return syscall.UTF16PtrFromString(path)
}

// MoveFile publishes the finished temporary copy on the same volume and
// refuses to replace an existing destination (including on FAT/exFAT).
func publishOutput(stage, dst string) error {
	from, err := outWindowsPath(stage)
	if err != nil {
		return err
	}
	to, err := outWindowsPath(dst)
	if err != nil {
		return err
	}
	return syscall.MoveFile(from, to)
}
