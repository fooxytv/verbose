package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// sessionOpen says whether a Claude Code session is open in a running
// process right now. A variable so a test can stand in for the machine.
var sessionOpen = func(id string) bool {
	home, err := os.UserHomeDir()
	if err != nil {
		return false
	}
	return claudeSessionOpen(filepath.Join(home, ".claude", "sessions"), id, processAlive)
}

// claudeSessionOpen reads Claude Code's records of open sessions
// (~/.claude/sessions/<pid>.json). A record whose process has gone is left
// over from a crash or a restart, and does not count.
func claudeSessionOpen(dir, id string, alive func(int) bool) bool {
	paths, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var r struct {
			PID       int    `json:"pid"`
			SessionID string `json:"sessionId"`
		}
		if json.Unmarshal(raw, &r) == nil && r.SessionID == id && r.PID > 0 && alive(r.PID) {
			return true
		}
	}
	return false
}
