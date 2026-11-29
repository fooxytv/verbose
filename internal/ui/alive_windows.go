package ui

import "os"

// processAlive: on Windows FindProcess opens the process, and fails when
// there is none with that id.
func processAlive(pid int) bool {
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	p.Release()
	return true
}
