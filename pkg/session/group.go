package session

import (
	"sort"
	"time"
)

// Grouping a session list so a subagent sits under the parent that spawned it.
//
// The list is otherwise ordered by last-update time alone, which scatters a
// session's agents among unrelated work: the poc session that prompted this had
// two agents carrying 78% of its replay steps and 193 of its 194 file changes,
// shown as three rows with nothing but a `◦` to connect them.

// GroupSubagents reorders infos so each subagent immediately follows its
// parent, preserving the order of everything else.
//
// A subagent whose parent is not in the list keeps its own place. That happens
// whenever the list is filtered to a project the parent is not in, or the
// parent's transcript has been deleted — and dropping it, or hoisting it to the
// end, would hide a run that still has its own cost and its own work.
func GroupSubagents(infos []SessionInfo) []SessionInfo {
	if len(infos) < 2 {
		return infos
	}

	present := make(map[string]bool, len(infos))
	for _, s := range infos {
		present[s.ID] = true
	}

	// Children are keyed by parent, in the order the agents finished, so a
	// parent's runs read as the sequence of work rather than the list's
	// newest-first order.
	children := make(map[string][]SessionInfo)
	for _, s := range infos {
		if s.IsAgent && s.ParentSessionID != "" && present[s.ParentSessionID] {
			children[s.ParentSessionID] = append(children[s.ParentSessionID], s)
		}
	}
	for id := range children {
		kids := children[id]
		sort.SliceStable(kids, func(i, j int) bool {
			return kids[i].LastUpdate.Before(kids[j].LastUpdate)
		})
	}

	out := make([]SessionInfo, 0, len(infos))
	for _, s := range infos {
		// Emitted under its parent rather than here.
		if s.IsAgent && s.ParentSessionID != "" && present[s.ParentSessionID] {
			continue
		}
		out = append(out, s)
		out = append(out, children[s.ID]...)
	}
	return out
}

// IsNestedUnder reports whether infos[i] is drawn as a child of the row above
// it: a subagent whose parent is somewhere in the same list.
//
// An orphan is not nested, because there is no parent row for it to sit under.
func IsNestedUnder(infos []SessionInfo, i int) bool {
	if i < 0 || i >= len(infos) {
		return false
	}
	s := infos[i]
	if !s.IsAgent || s.ParentSessionID == "" {
		return false
	}
	for _, other := range infos {
		if other.ID == s.ParentSessionID {
			return true
		}
	}
	return false
}

// IsLastChild reports whether infos[i] is the final subagent of its parent, so
// the tree connector can close with └ rather than ├.
func IsLastChild(infos []SessionInfo, i int) bool {
	if !IsNestedUnder(infos, i) {
		return false
	}
	parent := infos[i].ParentSessionID
	for j := i + 1; j < len(infos); j++ {
		if infos[j].IsAgent && infos[j].ParentSessionID == parent {
			return false
		}
		// The run of children ends at the next row belonging to anything else.
		break
	}
	return true
}

// RunGroup is one piece of work: a parent session and the subagents it
// spawned, parent first, then its agents in the order they ran.
//
// id may name the parent or any of its agents — switching between them should
// not depend on which one you opened first. A session with no agents, or an
// orphan whose parent is not in infos, returns just itself, so a caller can
// always treat the result as a ring.
func RunGroup(infos []SessionInfo, id string) []SessionInfo {
	var self *SessionInfo
	for i := range infos {
		if infos[i].ID == id {
			self = &infos[i]
			break
		}
	}
	if self == nil {
		return nil
	}

	parentID := self.ID
	if self.IsAgent && self.ParentSessionID != "" {
		parentID = self.ParentSessionID
	}

	var parent *SessionInfo
	for i := range infos {
		if infos[i].ID == parentID {
			parent = &infos[i]
			break
		}
	}
	if parent == nil {
		// An orphan: its parent is filtered out or gone, so it is its own group.
		return []SessionInfo{*self}
	}

	group := []SessionInfo{*parent}
	for _, s := range infos {
		if s.IsAgent && s.ParentSessionID == parentID {
			group = append(group, s)
		}
	}
	if len(group) > 1 {
		kids := group[1:]
		sort.SliceStable(kids, func(i, j int) bool {
			return kids[i].LastUpdate.Before(kids[j].LastUpdate)
		})
	}
	return group
}

// Folding a grouped list so a session's agents sit behind its row.
//
// Grouping alone stopped working at scale: one session that ran 186 agents was
// four screens of rows, with the parent that explained them scrolled away and
// a header counting 218 "sessions" on a machine that had eleven.

// RunSummary is what a parent row needs to know about the run it heads.
//
// The totals are the parent's and its agents' together. A collapsed row stands
// for the whole run, and the agents can cost more than the session that
// spawned them, so showing the parent's own figures would hide most of it.
type RunSummary struct {
	Agents       int       // subagents grouped under this parent
	Collapsed    bool      // their rows are not in ListView.Rows
	Tokens       int       // parent + agents
	CostUSD      float64   // parent + agents
	ToolCalls    int       // parent + agents
	Edits        int       // parent + agents: files written plus files created, each
	LinesAdded   int       // parent + agents
	LinesRemoved int       // parent + agents
	LastUpdate   time.Time // newest of the parent and its agents
}

// ListView is a session list ready to draw.
type ListView struct {
	Rows     []SessionInfo         // visible rows, each carrying its own numbers
	Runs     map[string]RunSummary // by parent id; only parents that have agents
	Sessions int                   // rows that are not a nested agent, before folding
	Agents   int                   // nested agents, before folding
}

// BuildList folds infos, which must already be ordered by GroupSubagents.
//
// A parent's agents are left out of Rows unless expanded names the parent or
// collapse is false. An agent whose parent is not in infos is not nested under
// anything: it is a row and counts as a session, exactly as IsNestedUnder has
// it. Ids in expanded that match nothing are ignored, because the set outlives
// the sessions it names.
func BuildList(infos []SessionInfo, expanded map[string]bool, collapse bool) ListView {
	view := ListView{
		Rows: make([]SessionInfo, 0, len(infos)),
		Runs: make(map[string]RunSummary),
	}

	present := make(map[string]bool, len(infos))
	for _, s := range infos {
		present[s.ID] = true
	}
	nested := func(s SessionInfo) bool {
		return s.IsAgent && s.ParentSessionID != "" && present[s.ParentSessionID]
	}

	add := func(run RunSummary, s SessionInfo) RunSummary {
		run.Tokens += s.TotalTokens()
		run.CostUSD += s.CostUSD
		run.ToolCalls += s.ToolCallCount
		run.Edits += len(s.FilesWritten) + len(s.FilesCreated)
		run.LinesAdded += s.LinesAdded
		run.LinesRemoved += s.LinesRemoved
		if s.LastUpdate.After(run.LastUpdate) {
			run.LastUpdate = s.LastUpdate
		}
		return run
	}

	// The parent's own numbers go in when its first agent is met, so a session
	// with no agents never gets a run at all.
	own := make(map[string]SessionInfo, len(infos))
	for _, s := range infos {
		if !nested(s) {
			own[s.ID] = s
		}
	}

	for _, s := range infos {
		if !nested(s) {
			view.Sessions++
			view.Rows = append(view.Rows, s)
			continue
		}

		view.Agents++
		parent := s.ParentSessionID
		run, ok := view.Runs[parent]
		if !ok {
			run = add(RunSummary{Collapsed: collapse && !expanded[parent]}, own[parent])
		}
		run.Agents++
		view.Runs[parent] = add(run, s)

		if !run.Collapsed {
			view.Rows = append(view.Rows, s)
		}
	}
	return view
}
