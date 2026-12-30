package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// foldListFixture is runFixture's parent with two agents, plus a second, newer
// parent with one agent and an older session with none, showing in the
// sessions list. Newest first, folded, that is: parent-2, parent-1, solo.
func foldListFixture(t *testing.T) Model {
	t.Helper()
	m := runFixture(t)

	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	project := filepath.Join(home, ".claude", "projects", "-repo")
	write := func(path string, lines ...string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	prompt := func(id, ts, text string) string {
		return `{"type":"user","uuid":"u-` + id + `","sessionId":"` + id + `","cwd":"/repo",` +
			`"timestamp":"` + ts + `","message":{"role":"user","content":"` + text + `"}}`
	}

	write(filepath.Join(project, "parent-2.jsonl"),
		prompt("parent-2", "2026-10-01T13:00:00Z", "the newer work"))
	write(filepath.Join(project, "parent-2", "subagents", "agent-cccc777788889999.jsonl"),
		prompt("parent-2", "2026-10-01T13:05:00Z", "brief for third"))
	write(filepath.Join(project, "solo.jsonl"),
		prompt("solo", "2026-10-01T11:00:00Z", "no agents here"))

	if err := m.store.Scan(); err != nil {
		t.Fatal(err)
	}
	m.mode = viewSessions
	m.selectedSession = nil
	m.cursor = 0
	m.refreshSessions()
	return m
}

// tap sends one key through the model's own handler. It is press with the
// keys that are not a rune, and without the command nothing here needs.
func tap(t *testing.T, m Model, key string) Model {
	t.Helper()
	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
	switch key {
	case "esc":
		msg = tea.KeyMsg{Type: tea.KeyEsc}
	case "down":
		msg = tea.KeyMsg{Type: tea.KeyDown}
	case "tab":
		msg = tea.KeyMsg{Type: tea.KeyTab}
	case "enter":
		msg = tea.KeyMsg{Type: tea.KeyEnter}
	}
	next, _ := m.handleKey(msg)
	out, ok := next.(Model)
	if !ok {
		t.Fatalf("handleKey returned %T, not a Model", next)
	}
	return out
}

func rowIDs(m Model) []string {
	out := make([]string, len(m.sessions))
	for i, s := range m.sessions {
		out[i] = s.ID
	}
	return out
}

func wantRows(t *testing.T, m Model, want ...string) {
	t.Helper()
	got := rowIDs(m)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("rows = %v, want %v", got, want)
	}
}

// cursorOn puts the cursor on the row for id.
func cursorOn(t *testing.T, m *Model, id string) {
	t.Helper()
	for i, s := range m.sessions {
		if s.ID == id {
			m.cursor = i
			return
		}
	}
	t.Fatalf("no row for %q in %v", id, rowIDs(*m))
}

func underCursor(t *testing.T, m Model) string {
	t.Helper()
	if m.cursor < 0 || m.cursor >= len(m.sessions) {
		t.Fatalf("cursor %d is outside %d rows", m.cursor, len(m.sessions))
	}
	return m.sessions[m.cursor].ID
}

const (
	agentA = "agent-aaaa111122223333"
	agentB = "agent-bbbb444455556666"
	agentC = "agent-cccc777788889999"
)

func TestListStartsWithEveryGroupFolded(t *testing.T) {
	m := foldListFixture(t)
	wantRows(t, m, "parent-2", "parent-1", "solo")
}

func TestZOpensAndClosesTheGroupUnderTheCursor(t *testing.T) {
	m := foldListFixture(t)
	cursorOn(t, &m, "parent-1")

	m = tap(t, m, "z")
	wantRows(t, m, "parent-2", "parent-1", agentA, agentB, "solo")
	if got := underCursor(t, m); got != "parent-1" {
		t.Errorf("cursor moved to %q on opening", got)
	}

	m = tap(t, m, "z")
	wantRows(t, m, "parent-2", "parent-1", "solo")
}

// From inside a group there is no parent row in reach once it scrolls away, so
// z on an agent closes the group it is in and goes back to the row that holds it.
func TestZOnAChildClosesItsGroupAndLandsOnTheParent(t *testing.T) {
	m := foldListFixture(t)
	cursorOn(t, &m, "parent-1")
	m = tap(t, m, "z")
	cursorOn(t, &m, agentB)

	m = tap(t, m, "z")
	wantRows(t, m, "parent-2", "parent-1", "solo")
	if got := underCursor(t, m); got != "parent-1" {
		t.Errorf("cursor is on %q, want the parent", got)
	}
}

func TestZOnASessionWithNoAgentsDoesNothing(t *testing.T) {
	m := foldListFixture(t)
	cursorOn(t, &m, "solo")

	m = tap(t, m, "z")
	wantRows(t, m, "parent-2", "parent-1", "solo")
	if got := underCursor(t, m); got != "solo" {
		t.Errorf("cursor moved to %q", got)
	}
}

func TestShiftZTogglesEveryGroup(t *testing.T) {
	m := foldListFixture(t)

	m = tap(t, m, "Z")
	wantRows(t, m, "parent-2", agentC, "parent-1", agentA, agentB, "solo")

	m = tap(t, m, "Z")
	wantRows(t, m, "parent-2", "parent-1", "solo")

	// One open and one closed: Z finishes opening rather than closing the one
	// that was opened on purpose.
	cursorOn(t, &m, "parent-1")
	m = tap(t, m, "z")
	m = tap(t, m, "Z")
	wantRows(t, m, "parent-2", agentC, "parent-1", agentA, agentB, "solo")
}

// A search shows every match as a row, so there is nothing to fold, and the
// groups that were open before it are open again after.
func TestZDoesNothingDuringASearch(t *testing.T) {
	m := foldListFixture(t)
	cursorOn(t, &m, "parent-2")
	m = tap(t, m, "z")

	m.listQuery = "first reporting"
	m.cursor = 0
	m.refreshSessions()
	during := rowIDs(m)
	if !strings.Contains(strings.Join(during, ","), agentA) {
		t.Fatalf("the search does not show the agent that matched: %v", during)
	}

	m = tap(t, m, "z")
	m = tap(t, m, "Z")
	wantRows(t, m, during...)

	m = tap(t, m, "esc")
	wantRows(t, m, "parent-2", agentC, "parent-1", "solo")
}

// Closing a group above the cursor slides every row up. The cursor is on a
// session, not on a row number, so it has to go with it.
func TestCursorStaysOnItsSessionWhenGroupsClose(t *testing.T) {
	m := foldListFixture(t)
	m = tap(t, m, "Z")
	cursorOn(t, &m, "solo")

	m = tap(t, m, "Z")
	wantRows(t, m, "parent-2", "parent-1", "solo")
	if got := underCursor(t, m); got != "solo" {
		t.Errorf("cursor is on %q, want solo", got)
	}
}

// And a cursor on an agent whose group Z closes goes to the parent, not to
// whichever row slid into that position.
func TestCursorOnAnAgentGoesToItsParentWhenEveryGroupCloses(t *testing.T) {
	m := foldListFixture(t)
	m = tap(t, m, "Z")
	cursorOn(t, &m, agentB)

	m = tap(t, m, "Z")
	if got := underCursor(t, m); got != "parent-1" {
		t.Errorf("cursor is on %q, want parent-1", got)
	}
}

// Deleting removes one transcript. The agents it leaves have nobody to sit
// under, and they still did their own work, so they become rows.
func TestDeletingACollapsedParentLeavesItsAgentsAsRows(t *testing.T) {
	m := foldListFixture(t)
	cursorOn(t, &m, "solo")

	if _, err := m.store.DeleteSession("parent-1"); err != nil {
		t.Fatal(err)
	}
	m.refreshSessions()

	got := strings.Join(rowIDs(m), ",")
	if !strings.Contains(got, agentA) || !strings.Contains(got, agentB) {
		t.Errorf("the orphaned agents are not rows: %v", rowIDs(m))
	}
	if strings.Contains(got, "parent-1") {
		t.Errorf("the deleted parent is still a row: %v", rowIDs(m))
	}
	underCursor(t, m)
	m.width, m.height = 140, 40
	if out := m.View(); out == "" {
		t.Error("the list rendered nothing")
	}
}

func TestAnAgentArrivingKeepsItsParentCollapsed(t *testing.T) {
	m := foldListFixture(t)

	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, ".claude", "projects", "-repo", "parent-1", "subagents",
		"agent-dddd000011112222.jsonl")
	line := `{"type":"user","uuid":"late","sessionId":"parent-1","isSidechain":true,"cwd":"/repo",` +
		`"timestamp":"2026-10-01T12:20:00Z","message":{"role":"user","content":"brief for late"}}`
	if err := os.WriteFile(path, []byte(line+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := m.store.Scan(); err != nil {
		t.Fatal(err)
	}
	m.refreshSessions()

	wantRows(t, m, "parent-2", "parent-1", "solo")
	run, ok := m.listView.Runs["parent-1"]
	if !ok {
		t.Fatal("no run for parent-1")
	}
	if run.Agents != 3 {
		t.Errorf("run has %d agents, want 3", run.Agents)
	}
}

// Space was already enter in this list. A fold key that took it would have
// stopped it opening the session.
func TestSpaceStillOpensTheSession(t *testing.T) {
	m := foldListFixture(t)
	cursorOn(t, &m, "parent-1")

	m = tap(t, m, " ")
	if m.mode != viewDetail {
		t.Fatalf("space left the list in mode %v, want the timeline", m.mode)
	}
	if m.selectedSession == nil || m.selectedSession.Info.ID != "parent-1" {
		t.Errorf("space opened %+v, want parent-1", m.selectedSession)
	}
}

// openProject is p on the first row: every session in the fixture is in the
// one project.
func openProject(t *testing.T, m Model) Model {
	t.Helper()
	m.width, m.height = 160, 200
	m = tap(t, m, "p")
	if m.mode != viewProject || m.selectedProject == nil {
		t.Fatalf("p did not open the project view (mode %v)", m.mode)
	}
	return m
}

func projectRowIDs(m Model) []string {
	out := make([]string, len(m.selectedProject.Sessions))
	for i, s := range m.selectedProject.Sessions {
		out[i] = s.ID
	}
	return out
}

// The project view lists the same sessions, so it has the same problem and
// gets the same answer.
func TestProjectViewFoldsAgents(t *testing.T) {
	m := openProject(t, foldListFixture(t))

	if got := strings.Join(projectRowIDs(m), ","); got != "parent-2,parent-1,solo" {
		t.Fatalf("project rows = %s, want the three sessions", got)
	}

	out := stripAnsi(m.View())
	if !strings.Contains(out, "Sessions (3)") || !strings.Contains(out, "◦ 3 agents") {
		t.Errorf("the session list is not headed 3 sessions and 3 agents:\n%s", out)
	}
	if strings.Contains(out, "brief for") {
		t.Errorf("a folded agent is still drawn:\n%s", out)
	}
	// The Stats block counts sessions too, and has to mean the same thing.
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "Sessions") && strings.Contains(line, "6") {
			t.Errorf("a line still counts the agents as sessions: %q", line)
		}
	}
}

func TestZInTheProjectViewSharesStateWithTheList(t *testing.T) {
	m := openProject(t, foldListFixture(t))
	m = tap(t, m, "tab") // parent-1

	m = tap(t, m, "z")
	if got := strings.Join(projectRowIDs(m), ","); got != strings.Join(
		[]string{"parent-2", "parent-1", agentA, agentB, "solo"}, ",") {
		t.Fatalf("project rows after z = %s", got)
	}
	if out := stripAnsi(m.View()); !strings.Contains(out, "├─◦") || !strings.Contains(out, "└─◦") {
		t.Errorf("the opened agents are not drawn as children:\n%s", out)
	}

	m = tap(t, m, "esc")
	if m.mode != viewSessions {
		t.Fatalf("esc left the project view in mode %v", m.mode)
	}
	wantRows(t, m, "parent-2", "parent-1", agentA, agentB, "solo")
}

// The project view is not always left by esc. Opening a session from it and
// backing out lands on the list by another route, and the list drew the group
// folded while the shared set said it was open.
func TestAGroupOpenedInTheProjectViewIsOpenHoweverTheListIsReached(t *testing.T) {
	m := openProject(t, foldListFixture(t))
	m = tap(t, m, "tab") // parent-1
	m = tap(t, m, "z")

	m = tap(t, m, "enter")
	if m.mode != viewDetail {
		t.Fatalf("enter left the project view in mode %v, want the timeline", m.mode)
	}
	m = tap(t, m, "esc")
	if m.mode != viewSessions {
		t.Fatalf("esc left the timeline in mode %v, want the sessions list", m.mode)
	}
	wantRows(t, m, "parent-2", "parent-1", agentA, agentB, "solo")
}

// Folding in the project view changes the rows of the list behind it. The
// list's cursor is on a session, and enter, d or c on return must still act
// on that one.
func TestListCursorKeepsItsSessionWhenTheProjectViewFolds(t *testing.T) {
	m := foldListFixture(t)
	cursorOn(t, &m, "solo")
	m = openProject(t, m)

	m = tap(t, m, "Z")
	m = tap(t, m, "esc")
	if m.mode != viewSessions {
		t.Fatalf("esc left the project view in mode %v", m.mode)
	}
	if got := underCursor(t, m); got != "solo" {
		t.Errorf("list cursor is on %q after folding in the project view, want solo", got)
	}
}

// Closing a group takes rows out from under the scroll position. Left where it
// was, the view is scrolled past its own end and up does nothing until the
// stale offset has been counted back down.
func TestClosingAGroupInTheProjectViewPullsTheScrollBack(t *testing.T) {
	m := openProject(t, foldListFixture(t))
	m = tap(t, m, "tab") // parent-1
	m = tap(t, m, "z")
	m = tap(t, m, "tab") // first agent
	m.projectScroll = 5

	m = tap(t, m, "z")
	if m.projectScroll != 3 {
		t.Errorf("scroll = %d after two rows closed above it, want 3", m.projectScroll)
	}

	m.projectScroll = 1
	m = tap(t, m, "z") // open: two rows more, the scroll stays
	m = tap(t, m, "z") // close: two fewer, and it cannot go below the top
	if m.projectScroll != 0 {
		t.Errorf("scroll = %d, want it held at the top", m.projectScroll)
	}
}

// A folded row stands for the whole run, but d removes one transcript. The
// prompt has to say what happens to the rest before the answer is yes.
func TestDeletePromptSaysAFoldedSessionsAgentsStay(t *testing.T) {
	m := foldListFixture(t)
	m.width, m.height = 200, 40
	cursorOn(t, &m, "parent-1")

	m = tap(t, m, "d")
	if m.confirmDelete == nil {
		t.Fatal("d did not arm the delete prompt")
	}
	if out := stripAnsi(m.View()); !strings.Contains(out, "its 2 agents stay") {
		t.Errorf("the prompt does not say the agents stay:\n%s", out)
	}

	m = tap(t, m, "n")
	cursorOn(t, &m, "solo")
	m = tap(t, m, "d")
	if out := stripAnsi(m.View()); strings.Contains(out, "agents stay") || strings.Contains(out, "agent stays") {
		t.Errorf("a session with no agents is warned about agents:\n%s", out)
	}
}

func TestShiftZInTheProjectViewOpensEveryGroup(t *testing.T) {
	m := openProject(t, foldListFixture(t))

	m = tap(t, m, "Z")
	if got := len(m.selectedProject.Sessions); got != 6 {
		t.Fatalf("Z left %d rows, want all 6: %v", got, projectRowIDs(m))
	}
	m = tap(t, m, "Z")
	if got := len(m.selectedProject.Sessions); got != 3 {
		t.Fatalf("Z again left %d rows, want 3: %v", got, projectRowIDs(m))
	}
}

func TestProjectCursorGoesToTheParentWhenItsGroupCloses(t *testing.T) {
	m := openProject(t, foldListFixture(t))
	m = tap(t, m, "tab") // parent-1
	m = tap(t, m, "z")
	m = tap(t, m, "tab") // first agent
	m = tap(t, m, "tab") // second agent
	if got := m.selectedProject.Sessions[m.projectCursor].ID; got != agentB {
		t.Fatalf("fixture cursor is on %q, want the second agent", got)
	}

	m = tap(t, m, "z")
	if m.projectCursor >= len(m.selectedProject.Sessions) {
		t.Fatalf("cursor %d is outside %d rows", m.projectCursor, len(m.selectedProject.Sessions))
	}
	if got := m.selectedProject.Sessions[m.projectCursor].ID; got != "parent-1" {
		t.Errorf("cursor is on %q, want parent-1", got)
	}
}

func TestProjectFooterNamesTheFoldKey(t *testing.T) {
	m := openProject(t, foldListFixture(t))
	if out := stripAnsi(m.View()); !strings.Contains(out, "z agents") {
		t.Errorf("the project footer does not offer z:\n%s", out)
	}
}

func TestFooterNamesTheFoldKey(t *testing.T) {
	m := foldListFixture(t)
	m.width, m.height = 200, 40

	if out := stripAnsi(m.View()); !strings.Contains(out, "z agents") {
		t.Errorf("the footer does not offer z:\n%s", out)
	}
}
