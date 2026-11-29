//go:build !windows

package ui

import (
	"errors"
	"syscall"
)

// processAlive: signal 0 checks a process exists without touching it. EPERM
// means it exists and belongs to someone else.
func processAlive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
