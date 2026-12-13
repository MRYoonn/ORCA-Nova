//go:build !windows

package main

import "os"

func publishOutput(stage, dst string) error {
	// Only the private copy is linked. The caller unlinks its temporary name.
	return os.Link(stage, dst)
}
