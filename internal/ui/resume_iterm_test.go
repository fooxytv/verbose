package ui

import "testing"

// PyCharm started with `pycharm .` from an iTerm2 shell inherits that shell's
// environment, ITERM_SESSION_ID included, and hands it to its own terminal.
// `c` there opened a tab in iTerm2 instead of continuing where it was pressed.
// The first case is the environment read off that PyCharm process.
func TestInITermIsNotFooledByAnInheritedSession(t *testing.T) {
	const id = "w0t5p0:FCE99B92-1141-4364-A8C0-63E0D1EF0059"
	cases := []struct {
		name string
		env  map[string]string
		want bool
	}{
		{"a JetBrains terminal started from iTerm2", map[string]string{
			"ITERM_SESSION_ID": id, "TERM_PROGRAM": "iTerm.app", "LC_TERMINAL": "iTerm2",
			"TERMINAL_EMULATOR": "JetBrains-JediTerm",
		}, false},
		{"a VS Code terminal started from iTerm2", map[string]string{
			"ITERM_SESSION_ID": id, "TERM_PROGRAM": "vscode",
		}, false},
		{"iTerm2 itself", map[string]string{
			"ITERM_SESSION_ID": id, "TERM_PROGRAM": "iTerm.app",
		}, true},
		{"iTerm2 with TERM_PROGRAM stripped", map[string]string{
			"ITERM_SESSION_ID": id,
		}, true},
		{"no iTerm2 at all", map[string]string{"TERM_PROGRAM": "Apple_Terminal"}, false},
	}
	for _, c := range cases {
		if got := inITerm(func(k string) string { return c.env[k] }); got != c.want {
			t.Errorf("%s: inITerm = %v, want %v", c.name, got, c.want)
		}
	}
}
