package ui

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestPlanStart(t *testing.T) {
	now := time.Date(2026, 11, 28, 14, 5, 0, 0, time.UTC)
	dir := t.TempDir()
	repo := filepath.Join(t.TempDir(), "app")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	base := startOptions{dir: dir, agent: "claude", mode: "agent", in: "auto"}

	// Plain Claude, opening where the machine says.
	p, err := planStart(base, "linux", now)
	if err != nil || p.cli != "claude" || len(p.args) != 0 || p.in != "tmux" || p.cwd != dir {
		t.Errorf("plain: %+v, %v", p, err)
	}
	if p, _ := planStart(base, "windows", now); p.in != "wt" {
		t.Errorf("windows opens in %q", p.in)
	}

	// Remote Control always carries a name, ahead of the prompt.
	o := base
	o.remote, o.prompt, o.title = true, "fix the login bug", "login fix"
	p, err = planStart(o, "linux", now)
	if want := []string{"--remote-control", "login-fix", "fix the login bug"}; err != nil || !reflect.DeepEqual(p.args, want) {
		t.Errorf("remote: %q, %v; want %q", p.args, err, want)
	}

	// Claude makes its own worktree; verbose makes one for the others.
	o = base
	o.dir, o.worktree = repo, true
	p, err = planStart(o, "linux", now)
	if want := []string{"--worktree", "claude-1128-1405"}; err != nil || !reflect.DeepEqual(p.args, want) || p.root != "" {
		t.Errorf("claude worktree: %+v, %v", p, err)
	}
	o.agent, o.treeName = "codex", "spike"
	p, err = planStart(o, "linux", now)
	if err != nil || len(p.args) != 0 || p.root != repo || p.tree != "spike" || p.name != "app-spike" {
		t.Errorf("codex worktree: %+v, %v", p, err)
	}

	for name, bad := range map[string]startOptions{
		"unknown agent":        {dir: dir, agent: "gpt", mode: "agent", in: "auto"},
		"codex orchestrator":   {dir: dir, agent: "codex", mode: "orchestrator", in: "auto"},
		"codex remote control": {dir: dir, agent: "codex", mode: "agent", in: "auto", remote: true},
		"missing folder":       {dir: filepath.Join(dir, "nope"), agent: "claude", mode: "agent", in: "auto"},
		"worktree outside git": {dir: dir, agent: "claude", mode: "agent", in: "auto", worktree: true},
		"bad worktree name":    {dir: repo, agent: "claude", mode: "agent", in: "auto", worktree: true, treeName: "../x"},
		"unknown target":       {dir: dir, agent: "claude", mode: "agent", in: "kitty"},
	} {
		if _, err := planStart(bad, "linux", now); err == nil {
			t.Errorf("%s: planned", name)
		}
	}
	// Nothing was made while planning.
	if _, err := os.Stat(filepath.Join(dir, "nope")); err == nil {
		t.Error("planning made the missing folder")
	}
}

// -resume reopens a session with its own CLI's spelling, in its folder; the
// agent comes from the id, not from -agent.
func TestPlanStartResume(t *testing.T) {
	now := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	base := startOptions{dir: dir, agent: "claude", mode: "agent", in: "auto"}
	was := sessionOpen
	t.Cleanup(func() { sessionOpen = was })
	sessionOpen = func(string) bool { return false } // not whatever this machine has open

	for id, want := range map[string][]string{
		"0b9c6a1e-5d2f-4c8a-9e3b-7f1a2b3c4d5e": {"claude", "--resume", "0b9c6a1e-5d2f-4c8a-9e3b-7f1a2b3c4d5e"},
		"cx-019a2b3c-4d5e":                     {"codex", "resume", "019a2b3c-4d5e"},
		"pi-2026-11-29_abc":                    {"pi", "--session", "2026-11-29_abc"},
		"oc-ses_123":                           {"opencode", "--session", "ses_123"},
	} {
		o := base
		o.resume = id
		p, err := planStart(o, "linux", now)
		if err != nil || p.cli != want[0] || !reflect.DeepEqual(p.args, want[1:]) || p.cwd != dir {
			t.Errorf("resume %s: %s %q in %s, %v; want %q", id, p.cli, p.args, p.cwd, err, want)
		}
	}

	// Remote Control still goes first, with its name, for Claude Code.
	o := base
	o.resume, o.remote, o.title = "abc-123", true, "login fix"
	p, err := planStart(o, "linux", now)
	if want := []string{"--remote-control", "login-fix", "--resume", "abc-123"}; err != nil || !reflect.DeepEqual(p.args, want) {
		t.Errorf("resume with remote control: %q, %v", p.args, err)
	}

	for name, bad := range map[string]startOptions{
		"not an id":           {resume: "abc; rm -rf ~"},
		"an option":           {resume: "--dangerously-skip-permissions"},
		"empty after prefix":  {resume: "cx-"},
		"with a worktree":     {resume: "abc", worktree: true},
		"as an orchestrator":  {resume: "abc", mode: "orchestrator"},
		"with a prompt":       {resume: "abc", prompt: "carry on"},
		"codex remote":        {resume: "cx-abc", remote: true},
		"folder that is gone": {resume: "abc", dir: filepath.Join(dir, "gone")},
	} {
		o := base
		o.resume, o.worktree, o.prompt, o.remote = bad.resume, bad.worktree, bad.prompt, bad.remote
		if bad.mode != "" {
			o.mode = bad.mode
		}
		if bad.dir != "" {
			o.dir = bad.dir
		}
		if _, err := planStart(o, "linux", now); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// A session open somewhere is not resumed again: two copies would both write
// to one conversation. Found by doing exactly that on mint-vm.
func TestResumeRefusesAnOpenSession(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "100.json"), []byte(`{"pid":100,"sessionId":"open-one","cwd":"/w"}`), 0o644)
	os.WriteFile(filepath.Join(dir, "200.json"), []byte(`{"pid":200,"sessionId":"crashed","cwd":"/w"}`), 0o644)
	os.WriteFile(filepath.Join(dir, "300.json"), []byte(``), 0o644)
	alive := func(pid int) bool { return pid == 100 }
	if !claudeSessionOpen(dir, "open-one", alive) {
		t.Error("an open session was not seen")
	}
	if claudeSessionOpen(dir, "crashed", alive) || claudeSessionOpen(dir, "never", alive) {
		t.Error("a session whose process has gone, or with no record, was taken as open")
	}

	was := sessionOpen
	t.Cleanup(func() { sessionOpen = was })
	sessionOpen = func(id string) bool { return id == "open-one" }
	o := startOptions{dir: t.TempDir(), agent: "claude", mode: "agent", in: "auto", resume: "open-one"}
	if _, err := planStart(o, "linux", time.Now()); err == nil || !strings.Contains(err.Error(), "already open") {
		t.Errorf("resuming an open session: %v", err)
	}
	o.resume = "closed-one"
	if _, err := planStart(o, "linux", time.Now()); err != nil {
		t.Errorf("resuming a closed session: %v", err)
	}
}

func TestStartName(t *testing.T) {
	now := time.Date(2026, 11, 28, 14, 5, 0, 0, time.UTC)
	for _, c := range []struct{ title, folder, tree, want string }{
		{"", "verbose", "", "verbose-1128-1405"},
		{"", "verbose", "claude-1128-1405", "verbose-claude-1128-1405"},
		{"fix: the login.bug", "x", "", "fix-the-login-bug"},
		{"", "my.site", "", "my-site-1128-1405"},
		{"...", "x", "", "agent-1128-1405"},
		{strings.Repeat("a", 90), "x", "", strings.Repeat("a", 60)},
	} {
		if got := startName(c.title, c.folder, c.tree, now); got != c.want {
			t.Errorf("startName(%q, %q, %q) = %q, want %q", c.title, c.folder, c.tree, got, c.want)
		}
	}
}

// The prompt reaches the CLI as an argument, never as shell text.
func TestTmuxStartArgs(t *testing.T) {
	got := tmuxStartArgs("app-1", "/w/app", "/bin/bash", "claude", []string{"fix it; rm -rf ~ $(whoami)"})
	want := []string{"new-session", "-d", "-s", "app-1", "-c", "/w/app", "--", "/bin/bash", "-lc", `exec "$0" "$@"`, "claude", "fix it; rm -rf ~ $(whoami)"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q\nwant %q", got, want)
	}
	if got := tmuxStartArgs("a", "/", "", "codex", nil); got[7] != "/bin/sh" {
		t.Errorf("no SHELL: %q", got)
	}
}

func TestRunStartRefusesBeforeStarting(t *testing.T) {
	var out, errb bytes.Buffer
	if code := RunStart([]string{"-dir", filepath.Join(t.TempDir(), "gone"), "hello"}, &out, &errb); code != 2 || !strings.Contains(errb.String(), "is not a folder") || out.Len() != 0 {
		t.Errorf("code %d, out %q, err %q", code, out.String(), errb.String())
	}
}
