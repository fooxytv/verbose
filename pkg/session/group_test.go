package session

import (
	"testing"
	"time"
)

func at(min int) time.Time {
	return time.Date(2026, 10, 12, 10, min, 0, 0, time.UTC)
}

func ids(infos []SessionInfo) []string {
	out := make([]string, len(infos))
	for i, s := range infos {
		out[i] = s.ID
	}
	return out
}

func eq(t *testing.T, got []string, want ...string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("order = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("order = %v, want %v", got, want)
		}
	}
}

// A subagent belongs under the parent that spawned it, wherever its own
// timestamp would otherwise put it.
func TestGroupSubagentsPullsChildrenUnderTheirParent(t *testing.T) {
	infos := []SessionInfo{
		{ID: "other-new", LastUpdate: at(50)},
		{ID: "agent-2", IsAgent: true, ParentSessionID: "parent", LastUpdate: at(40)},
		{ID: "parent", LastUpdate: at(30)},
		{ID: "agent-1", IsAgent: true, ParentSessionID: "parent", LastUpdate: at(20)},
		{ID: "other-old", LastUpdate: at(10)},
	}
	got := GroupSubagents(infos)

	// Children follow the parent, oldest first: a parent's runs read as the
	// sequence of work, not the list's newest-first order.
	eq(t, ids(got), "other-new", "parent", "agent-1", "agent-2", "other-old")
}

// Filtering to one project, or deleting a parent's transcript, leaves a
// subagent with nobody to sit under. It still has its own cost and its own
// work, so it keeps its place rather than being dropped or hoisted away.
func TestGroupSubagentsKeepsOrphansWhereTheyAre(t *testing.T) {
	infos := []SessionInfo{
		{ID: "a", LastUpdate: at(30)},
		{ID: "orphan", IsAgent: true, ParentSessionID: "not-in-this-list", LastUpdate: at(20)},
		{ID: "b", LastUpdate: at(10)},
	}
	eq(t, ids(GroupSubagents(infos)), "a", "orphan", "b")
}

func TestGroupSubagentsHandlesSeveralParents(t *testing.T) {
	infos := []SessionInfo{
		{ID: "p1", LastUpdate: at(50)},
		{ID: "p2", LastUpdate: at(40)},
		{ID: "p2-kid", IsAgent: true, ParentSessionID: "p2", LastUpdate: at(35)},
		{ID: "p1-kid", IsAgent: true, ParentSessionID: "p1", LastUpdate: at(30)},
	}
	eq(t, ids(GroupSubagents(infos)), "p1", "p1-kid", "p2", "p2-kid")
}

func TestGroupSubagentsLeavesShortListsAlone(t *testing.T) {
	eq(t, ids(GroupSubagents(nil)))
	one := []SessionInfo{{ID: "only"}}
	eq(t, ids(GroupSubagents(one)), "only")
}

// The connector closes with └ on the last child and ├ on the others, so a run
// of agents reads as one block.
func TestNestingPredicates(t *testing.T) {
	infos := GroupSubagents([]SessionInfo{
		{ID: "parent", LastUpdate: at(30)},
		{ID: "k1", IsAgent: true, ParentSessionID: "parent", LastUpdate: at(10)},
		{ID: "k2", IsAgent: true, ParentSessionID: "parent", LastUpdate: at(20)},
		{ID: "after", LastUpdate: at(5)},
		{ID: "orphan", IsAgent: true, ParentSessionID: "gone", LastUpdate: at(1)},
	})
	eq(t, ids(infos), "parent", "k1", "k2", "after", "orphan")

	for i, want := range []bool{false, true, true, false, false} {
		if got := IsNestedUnder(infos, i); got != want {
			t.Errorf("IsNestedUnder(%d) [%s] = %v, want %v", i, infos[i].ID, got, want)
		}
	}
	if IsLastChild(infos, 1) {
		t.Error("k1 is not the last child; it must use ├")
	}
	if !IsLastChild(infos, 2) {
		t.Error("k2 is the last child; it must use └")
	}

	// Out of range must not panic.
	IsNestedUnder(infos, -1)
	IsNestedUnder(infos, 99)
	IsLastChild(infos, 99)
}

// Switching between a parent and its agents must not depend on which one you
// opened first, so any member returns the same group.
func TestRunGroupIsTheSameFromEitherEnd(t *testing.T) {
	infos := []SessionInfo{
		{ID: "unrelated", LastUpdate: at(60)},
		{ID: "parent", LastUpdate: at(50)},
		{ID: "k2", IsAgent: true, ParentSessionID: "parent", LastUpdate: at(40)},
		{ID: "k1", IsAgent: true, ParentSessionID: "parent", LastUpdate: at(20)},
	}
	want := []string{"parent", "k1", "k2"}

	for _, from := range want {
		if got := ids(RunGroup(infos, from)); len(got) != 3 ||
			got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
			t.Errorf("RunGroup(%q) = %v, want %v", from, got, want)
		}
	}
}

func TestRunGroupOfASessionWithNoAgents(t *testing.T) {
	infos := []SessionInfo{{ID: "alone", LastUpdate: at(10)}}
	eq(t, ids(RunGroup(infos, "alone")), "alone")
}

// An orphan is its own group rather than nothing, so a caller can always treat
// the result as a ring to cycle through.
func TestRunGroupOfAnOrphan(t *testing.T) {
	infos := []SessionInfo{
		{ID: "orphan", IsAgent: true, ParentSessionID: "gone", LastUpdate: at(10)},
	}
	eq(t, ids(RunGroup(infos, "orphan")), "orphan")
}

func TestRunGroupOfAnUnknownID(t *testing.T) {
	if got := RunGroup([]SessionInfo{{ID: "a"}}, "nope"); got != nil {
		t.Errorf("RunGroup of an unknown id = %v, want nil", got)
	}
}

// foldFixture is a list as GroupSubagents leaves it: a parent with two agents,
// a session with none, and an agent whose parent is not in the list.
func foldFixture() []SessionInfo {
	return []SessionInfo{
		{ID: "p", CostUSD: 2, ToolCallCount: 10, InputTokens: 100, LinesAdded: 5, LinesRemoved: 1,
			FilesWritten: []string{"a.go"}, LastUpdate: at(1)},
		{ID: "a1", IsAgent: true, ParentSessionID: "p", CostUSD: 3, ToolCallCount: 4, InputTokens: 20,
			LinesAdded: 7, LinesRemoved: 2, FilesWritten: []string{"b.go"}, FilesCreated: []string{"c.go"},
			LastUpdate: at(5)},
		{ID: "a2", IsAgent: true, ParentSessionID: "p", CostUSD: 4, ToolCallCount: 1, TokensTotal: 3,
			LastUpdate: at(3)},
		{ID: "s", CostUSD: 1, LastUpdate: at(0)},
		{ID: "o", IsAgent: true, ParentSessionID: "gone", CostUSD: 8, LastUpdate: at(0)},
	}
}

// One row per real session is the default: a parent stands for its whole run,
// so what the run cost has to travel with it rather than vanish with the rows.
func TestBuildListCollapsesByDefault(t *testing.T) {
	v := BuildList(foldFixture(), nil, true)

	eq(t, ids(v.Rows), "p", "s", "o")
	run, ok := v.Runs["p"]
	if !ok {
		t.Fatalf("no run recorded for the parent: %v", v.Runs)
	}
	if run.Agents != 2 || !run.Collapsed {
		t.Fatalf("run = %+v, want 2 agents, collapsed", run)
	}
	if run.CostUSD != 9 {
		t.Fatalf("run cost = %v, want 9", run.CostUSD)
	}
	if !run.LastUpdate.Equal(at(5)) {
		t.Fatalf("run last update = %v, want the newest agent's %v", run.LastUpdate, at(5))
	}
	if v.Sessions != 3 || v.Agents != 2 {
		t.Fatalf("counts = %d sessions, %d agents, want 3 and 2", v.Sessions, v.Agents)
	}
}

func TestBuildListExpandsOneParent(t *testing.T) {
	v := BuildList(foldFixture(), map[string]bool{"p": true}, true)

	eq(t, ids(v.Rows), "p", "a1", "a2", "s", "o")
	run, ok := v.Runs["p"]
	if !ok {
		t.Fatal("no run recorded for the parent")
	}
	if run.Collapsed {
		t.Fatal("an expanded parent is reported as collapsed")
	}
	if run.Agents != 2 || run.CostUSD != 9 {
		t.Fatalf("run = %+v: expanding must not change the totals", run)
	}
	if v.Sessions != 3 || v.Agents != 2 {
		t.Fatalf("counts = %d sessions, %d agents, want 3 and 2", v.Sessions, v.Agents)
	}
}

// A search has to show the agent that matched, not the parent it hides behind.
func TestBuildListWithoutCollapseShowsEverything(t *testing.T) {
	v := BuildList(foldFixture(), nil, false)

	eq(t, ids(v.Rows), "p", "a1", "a2", "s", "o")
	run, ok := v.Runs["p"]
	if !ok {
		t.Fatal("no run recorded for the parent")
	}
	if run.Collapsed {
		t.Fatal("nothing is collapsed when collapsing is off")
	}
}

func TestBuildListKeepsOrphansAsRows(t *testing.T) {
	v := BuildList(foldFixture(), nil, true)

	found := false
	for _, r := range v.Rows {
		if r.ID == "o" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the orphan is not a row: %v", ids(v.Rows))
	}
	if _, ok := v.Runs["gone"]; ok {
		t.Fatal("a run was recorded for a parent that is not in the list")
	}
	if _, ok := v.Runs["o"]; ok {
		t.Fatal("an orphan with no agents of its own has a run")
	}
}

func TestBuildListSumsEveryTotal(t *testing.T) {
	v := BuildList(foldFixture(), nil, true)
	run, ok := v.Runs["p"]
	if !ok {
		t.Fatal("no run recorded for the parent")
	}

	if run.Tokens != 123 {
		t.Errorf("tokens = %d, want 100+20+3", run.Tokens)
	}
	if run.ToolCalls != 15 {
		t.Errorf("tool calls = %d, want 10+4+1", run.ToolCalls)
	}
	if run.Edits != 3 {
		t.Errorf("edits = %d, want 1+2+0", run.Edits)
	}
	if run.LinesAdded != 12 || run.LinesRemoved != 3 {
		t.Errorf("lines = +%d -%d, want +12 -3", run.LinesAdded, run.LinesRemoved)
	}
}

// The expanded set outlives the sessions it names: a deleted parent's id is
// still in it, and must not change what anything else does.
func TestBuildListIgnoresStaleExpandedIDs(t *testing.T) {
	v := BuildList(foldFixture(), map[string]bool{"nope": true}, true)

	eq(t, ids(v.Rows), "p", "s", "o")
	if run, ok := v.Runs["p"]; !ok || !run.Collapsed {
		t.Fatalf("run = %+v, %v: a stale id opened a group", run, ok)
	}
}

func TestBuildListOfNothing(t *testing.T) {
	v := BuildList(nil, nil, true)

	if len(v.Rows) != 0 || v.Sessions != 0 || v.Agents != 0 || len(v.Runs) != 0 {
		t.Fatalf("an empty list built %+v", v)
	}
}
