package ui

import "github.com/fooxytv/verbose/pkg/session"

// Opening and closing a session's agents with z and Z.
//
// The list folds every group by default (session.BuildList), so the keys are
// the only way to the agents' own rows. Both the sessions list and the project
// view use these, over the one expanded set, so a group opened in either is
// open in the other.

// toggleGroup opens or closes the run the row belongs to, and returns the id
// the cursor should rest on: the parent's. "" means the row heads no run and
// sits in none, and nothing changed.
//
// On an agent it closes the group rather than toggling: an agent's row is only
// on screen while its group is open, and its parent may be screens above.
func (m *Model) toggleGroup(row session.SessionInfo, view session.ListView) (restOn string) {
	if m.expanded == nil {
		m.expanded = make(map[string]bool)
	}

	if run, ok := view.Runs[row.ID]; ok {
		if run.Collapsed {
			m.expanded[row.ID] = true
		} else {
			delete(m.expanded, row.ID)
		}
		return row.ID
	}

	if row.IsAgent && row.ParentSessionID != "" {
		if _, ok := view.Runs[row.ParentSessionID]; ok {
			delete(m.expanded, row.ParentSessionID)
			return row.ParentSessionID
		}
	}
	return ""
}

// toggleAllGroups opens every run in view if any is closed, and otherwise
// closes them all. Opening wins a mixed list: one group opened on purpose is
// not a reason to close it.
//
// Only the runs in view are touched. The project view shows one project's
// sessions, and closing groups it cannot see would undo work in the list.
func (m *Model) toggleAllGroups(view session.ListView) {
	if m.expanded == nil {
		m.expanded = make(map[string]bool)
	}

	anyClosed := false
	for _, run := range view.Runs {
		if run.Collapsed {
			anyClosed = true
			break
		}
	}
	for id := range view.Runs {
		if anyClosed {
			m.expanded[id] = true
		} else {
			delete(m.expanded, id)
		}
	}
}

// cursorFor is the index of id in rows, or of fallback when id is no longer a
// row, or old clamped into range when neither is.
//
// The cursor is on a session, not a row number: closing a group slides every
// row beneath it up, and a cursor left at its old index is on something else.
func cursorFor(rows []session.SessionInfo, id, fallback string, old int) int {
	for _, want := range []string{id, fallback} {
		if want == "" {
			continue
		}
		for i, s := range rows {
			if s.ID == want {
				return i
			}
		}
	}
	if old >= len(rows) {
		old = len(rows) - 1
	}
	if old < 0 {
		old = 0
	}
	return old
}

// setProject shows proj with its agents folded.
//
// proj.Sessions becomes the visible rows, so projectCursor and every handler
// that indexes it keep working on what is on screen. GetProjectInfo builds a
// fresh ProjectInfo each call, so nothing the store holds is changed.
func (m *Model) setProject(proj *session.ProjectInfo) {
	m.projectView = session.BuildList(proj.Sessions, m.expanded, true)
	proj.Sessions = m.projectView.Rows
	m.selectedProject = proj
	if m.projectCursor >= len(proj.Sessions) {
		m.projectCursor = max(0, len(proj.Sessions)-1)
	}
}

// foldProject is z (all false) or Z (all true) in the project view.
func (m *Model) foldProject(all bool) {
	if m.selectedProject == nil || m.projectCursor < 0 ||
		m.projectCursor >= len(m.selectedProject.Sessions) {
		return
	}
	row := m.selectedProject.Sessions[m.projectCursor]
	restOn := row.ID

	if all {
		m.toggleAllGroups(m.projectView)
	} else if restOn = m.toggleGroup(row, m.projectView); restOn == "" {
		return
	}

	// The rows on screen are the folded ones; the full list has to come from
	// the store again to be folded differently.
	proj := m.store.GetProjectInfo(m.selectedProject.ProjectDir)
	if proj == nil {
		return
	}
	old := m.projectCursor
	before := len(m.selectedProject.Sessions)
	m.setProject(proj)
	m.projectCursor = cursorFor(proj.Sessions, restOn, row.ParentSessionID, old)

	// Rows that closed came out from under the scroll position. Left alone it
	// points past the end of the view — the renderer clamps what it draws, not
	// what is stored — and up does nothing until that has been counted down.
	if closed := before - len(proj.Sessions); closed > 0 {
		m.projectScroll = max(0, m.projectScroll-closed)
	}

	// The sessions list shares the expanded set, and esc is not the only way
	// back to it: opening a session from here and backing out gets there by
	// another route. Fold it now rather than at each way out — and keep its
	// cursor on the session it was on, because its rows have just moved.
	if m.cursor >= 0 && m.cursor < len(m.sessions) {
		under := m.sessions[m.cursor]
		oldCursor := m.cursor
		m.refreshSessions()
		m.cursor = cursorFor(m.sessions, under.ID, under.ParentSessionID, oldCursor)
		return
	}
	m.refreshSessions()
}

// agentsUnder is how many agents the session with this id spawned, whether or
// not their rows are showing.
func (m Model) agentsUnder(id string) int {
	if m.store == nil {
		return 0
	}
	n := 0
	for _, s := range m.store.GetSessions() {
		if s.IsAgent && s.ParentSessionID == id {
			n++
		}
	}
	return n
}

// foldSessions is z (all false) or Z (all true) in the sessions list.
//
// A search shows every match as its own row, so there is nothing to fold
// while one is narrowing the list.
func (m *Model) foldSessions(all bool) {
	if m.listQuery != "" || m.cursor < 0 || m.cursor >= len(m.sessions) {
		return
	}
	row := m.sessions[m.cursor]
	restOn := row.ID

	if all {
		m.toggleAllGroups(m.listView)
	} else if restOn = m.toggleGroup(row, m.listView); restOn == "" {
		return
	}

	old := m.cursor
	m.refreshSessions()
	m.cursor = cursorFor(m.sessions, restOn, row.ParentSessionID, old)
}
