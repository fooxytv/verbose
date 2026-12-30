package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/fooxytv/verbose/pkg/session"
)

// foldInfos is a list as the store hands it over: a parent with two agents and
// a session with none. The agents cost more than the parent, which is the case
// the collapsed row exists for.
func foldInfos() []session.SessionInfo {
	now := time.Now()
	return []session.SessionInfo{
		{ID: "p", ProjectName: "repo", Title: "parent work", CostUSD: 262.69, LastUpdate: now},
		{ID: "agent-1", ProjectName: "repo", Title: "first brief", CostUSD: 500,
			IsAgent: true, ParentSessionID: "p", LastUpdate: now},
		{ID: "agent-2", ProjectName: "repo", Title: "second brief", CostUSD: 76.31,
			IsAgent: true, ParentSessionID: "p", LastUpdate: now},
		{ID: "s", ProjectName: "repo", Title: "plain session", CostUSD: 1, LastUpdate: now},
	}
}

// listLine is the rendered row carrying needle, with the colour stripped.
func listLine(t *testing.T, out, needle string) string {
	t.Helper()
	for _, line := range strings.Split(stripAnsi(out), "\n") {
		if strings.Contains(line, needle) {
			return line
		}
	}
	t.Fatalf("no row contains %q in:\n%s", needle, stripAnsi(out))
	return ""
}

// A collapsed row stands for the whole run. The agents here cost three times
// what the parent did, so the parent's own figure would hide most of the bill.
func TestCollapsedParentShowsRunTotals(t *testing.T) {
	view := session.BuildList(foldInfos(), nil, true)
	out := renderSessionsList(view, nil, "", 0, 160, 40)

	row := listLine(t, out, "parent work")
	if !strings.Contains(row, "$839.0000") {
		t.Errorf("collapsed parent does not show the run's cost:\n%s", row)
	}
	if !strings.Contains(row, "◦ 2") {
		t.Errorf("collapsed parent does not say how many agents it holds:\n%s", row)
	}
	if !strings.HasPrefix(strings.TrimLeft(row, " ▸"), "+●") {
		t.Errorf("collapsed parent is not marked +●:\n%s", row)
	}
	if strings.Contains(stripAnsi(out), "first brief") {
		t.Errorf("a collapsed parent's agent is still a row:\n%s", stripAnsi(out))
	}
}

// The list is sorted by each session's own last update. A folded row that
// showed its newest agent's time instead read "10s" underneath rows reading
// "5m", which looks like a list that has lost its order.
func TestFoldedParentKeepsItsOwnAgo(t *testing.T) {
	now := time.Now()
	infos := []session.SessionInfo{
		{ID: "p", Title: "parent work", LastUpdate: now.Add(-3 * time.Hour)},
		{ID: "agent-1", IsAgent: true, ParentSessionID: "p", LastUpdate: now.Add(-10 * time.Second)},
	}
	out := renderSessionsList(session.BuildList(infos, nil, true), nil, "", 0, 160, 40)

	row := listLine(t, out, "parent work")
	if !strings.Contains(row, "3h0m") {
		t.Errorf("folded parent does not show its own age:\n%s", row)
	}
}

func TestExpandedParentShowsItsOwnNumbers(t *testing.T) {
	view := session.BuildList(foldInfos(), map[string]bool{"p": true}, true)
	out := renderSessionsList(view, nil, "", 0, 160, 40)

	row := listLine(t, out, "parent work")
	if !strings.Contains(row, "$262.6900") {
		t.Errorf("expanded parent does not show its own cost:\n%s", row)
	}
	if !strings.HasPrefix(strings.TrimLeft(row, " ▸"), "-●") {
		t.Errorf("expanded parent is not marked -●:\n%s", row)
	}
	if !strings.Contains(row, "◦ 2") {
		t.Errorf("expanded parent lost its agent count:\n%s", row)
	}
	if first := listLine(t, out, "first brief"); !strings.Contains(first, "├─◦") {
		t.Errorf("first agent is not drawn as a child:\n%s", first)
	}
	if last := listLine(t, out, "second brief"); !strings.Contains(last, "└─◦") {
		t.Errorf("last agent does not close the group:\n%s", last)
	}
}

// The parent row above already names the project; 186 rows repeating it is
// what made a nested list read as a flat one.
func TestChildRowsLeaveTheProjectBlank(t *testing.T) {
	view := session.BuildList(foldInfos(), map[string]bool{"p": true}, true)
	out := renderSessionsList(view, nil, "", 0, 160, 40)

	if child := listLine(t, out, "first brief"); strings.Contains(child, "repo") {
		t.Errorf("an agent row repeats the project:\n%s", child)
	}
	if parent := listLine(t, out, "parent work"); !strings.Contains(parent, "repo") {
		t.Errorf("the parent row lost its project:\n%s", parent)
	}
}

func TestHeaderCountsSessionsAndAgentsApart(t *testing.T) {
	infos := append(foldInfos(), session.SessionInfo{
		ID: "agent-3", Title: "third brief", IsAgent: true, ParentSessionID: "p"})
	infos = session.GroupSubagents(infos)

	header := strings.Split(stripAnsi(renderSessionsList(
		session.BuildList(infos, nil, true), nil, "", 0, 160, 40)), "\n")[0]
	if !strings.Contains(header, "Sessions (2)") || !strings.Contains(header, "◦ 3 agents") {
		t.Errorf("header = %q, want 2 sessions and 3 agents", header)
	}

	one := session.BuildList(foldInfos()[:2], nil, true)
	header = strings.Split(stripAnsi(renderSessionsList(one, nil, "", 0, 160, 40)), "\n")[0]
	if !strings.Contains(header, "◦ 1 agent") || strings.Contains(header, "agents") {
		t.Errorf("header = %q, want a singular agent", header)
	}

	none := session.BuildList(foldInfos()[3:], nil, true)
	header = strings.Split(stripAnsi(renderSessionsList(none, nil, "", 0, 160, 40)), "\n")[0]
	if !strings.Contains(header, "Sessions (1)") || strings.Contains(header, "◦") {
		t.Errorf("header = %q, want one session and no agent count", header)
	}
}

// The legend beside the header counts sessions by source. Opening a group must
// not change it: on a real list it went from "claude 10" to "claude 196".
func TestLegendCountsSessionsNotOpenAgentRows(t *testing.T) {
	infos := append(foldInfos(), session.SessionInfo{ID: "c", Source: "codex", Title: "a codex thread"})

	for name, expanded := range map[string]map[string]bool{"folded": nil, "open": {"p": true}} {
		view := session.BuildList(infos, expanded, true)
		header := strings.Split(stripAnsi(renderSessionsList(view, nil, "", 0, 200, 40)), "\n")[0]
		if !strings.Contains(header, "claude 2") || !strings.Contains(header, "codex 1") {
			t.Errorf("%s: header = %q, want claude 2 and codex 1", name, header)
		}
	}
}

// The count goes inside the label column, so nothing to its right may move and
// the row may not outgrow the width it was given — at any width, including the
// one where the label is down to its eight-column floor.
func TestRowWidthHoldsAtEveryTerminalWidth(t *testing.T) {
	for _, agents := range []int{1, 186} {
		infos := []session.SessionInfo{
			{ID: "p", ProjectName: "repo", Title: "a parent with a long enough title to be cut", CostUSD: 2},
		}
		for i := 0; i < agents; i++ {
			infos = append(infos, session.SessionInfo{ID: fmt.Sprintf("agent-%d", i),
				IsAgent: true, ParentSessionID: "p", CostUSD: 1})
		}
		view := session.BuildList(infos, nil, true)
		run, ok := view.Runs["p"]
		if !ok {
			t.Fatal("no run for the parent")
		}
		// The same cost as the run: the column is right-aligned, so a figure
		// of a different length starts in a different place on any row.
		plainInfo := session.SessionInfo{ID: "s", ProjectName: "repo", Title: "plain", CostUSD: run.CostUSD}

		for _, width := range []int{60, 93, 120, 200} {
			parent := stripAnsi(formatSessionRow(infos[0], width, rowDecor{run: &run}))
			plain := stripAnsi(formatSessionRow(plainInfo, width, rowDecor{}))

			if got := terminalColumns(parent); got > width-2 {
				t.Errorf("%d agents at width %d: row is %d columns, over %d:\n%s",
					agents, width, got, width-2, parent)
			}
			if width < 93 {
				continue // the cost column is cut off for both rows down here
			}
			if !strings.Contains(parent, fmt.Sprintf("◦ %d", agents)) {
				t.Errorf("%d agents at width %d: the count is gone:\n%s", agents, width, parent)
			}
			if a, b := runeIndex(parent, "$"), runeIndex(plain, "$"); a != b || a < 0 {
				t.Errorf("%d agents at width %d: cost starts at column %d on the parent, %d on a plain row",
					agents, width, a, b)
			}
		}
	}
}

// A search has to show the agent that matched, not the parent it sits behind.
func TestSearchShowsEveryMatchUncollapsed(t *testing.T) {
	view := session.BuildList(foldInfos(), nil, false)
	out := stripAnsi(renderSessionsList(view, nil, "brief", 0, 160, 40))

	if !strings.Contains(out, "first brief") || !strings.Contains(out, "second brief") {
		t.Errorf("a search hid the agents:\n%s", out)
	}
	if strings.Contains(out, "+●") {
		t.Errorf("a row is marked collapsed during a search:\n%s", out)
	}
	// Nor as open, nor with a count: z does nothing here, and the count would
	// be of the agents that matched, not of the agents the session has.
	// On the row, that is: the header's own agent count stays.
	parent := listLine(t, out, "parent work")
	if strings.Contains(parent, "-●") || strings.Contains(parent, "◦ 2") {
		t.Errorf("a search result carries a fold marker or an agent count:\n%s", parent)
	}
	if !strings.Contains(parent, "$262.6900") {
		t.Errorf("a search result does not show its own cost:\n%s", parent)
	}
}
