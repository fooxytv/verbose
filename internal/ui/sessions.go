package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/fooxytv/verbose/pkg/session"
)

// renderSessionsList renders the sessions list view.
//
// matches is empty unless a search is narrowing the list, in which case it
// says why each row survived — keyed by session id.
//
// view is the list already folded: a session's agents are rows only where its
// group is open, so the cursor and the scroll both count what is on screen.
func renderSessionsList(view session.ListView, matches map[string]session.Match,
	query string, cursor int, width, height int) string {
	var b strings.Builder
	sessions := view.Rows

	// Header. Agents are counted apart: one session that ran 186 of them made
	// this read "Sessions (218)" on a machine with eleven.
	header := headerStyle.Render(fmt.Sprintf(" verbose — Sessions (%d)", view.Sessions))
	if n := agentCount(view.Agents); n != "" {
		header += "  " + mutedStyle.Render(n)
	}
	if query != "" {
		header += "  " + searchPromptStyle.Render(" "+truncateRunes(query, 24)+" ") +
			mutedStyle.Render("  esc to clear")
	}
	if legend := sourceLegend(sessions); legend != "" {
		header += "  " + legend
	}
	b.WriteString(header)
	b.WriteString("\n")

	// Column headers
	labelWidth := sessionLabelWidth(width)
	cols := fmt.Sprintf("  %-4s  %-18s  %-*s  %7s  %9s  %8s  %5s  %5s  %11s",
		"", "PROJECT", labelWidth, "LABEL", "AGO", "TOKENS", "COST", "TOOLS", "EDITS", "CHURN")
	b.WriteString(mutedStyle.Render(truncateRunes(cols, width)))
	b.WriteString("\n")
	b.WriteString(mutedStyle.Render(strings.Repeat("─", min(width, sessionFixedWidth+labelWidth))))
	b.WriteString("\n")

	if len(sessions) == 0 {
		b.WriteString("\n")
		b.WriteString(dimStyle.Render("  No sessions found. Start Claude Code to see sessions here."))
		b.WriteString("\n")
		return b.String()
	}

	// Calculate visible range for scrolling
	listHeight := height - 6
	if listHeight < 1 {
		listHeight = 1
	}

	start := 0
	if cursor >= listHeight {
		start = cursor - listHeight + 1
	}
	end := start + listHeight
	if end > len(sessions) {
		end = len(sessions)
	}

	for i := start; i < end; i++ {
		s := sessions[i]
		// A row whose TITLE did not match has to say what did, or a result
		// list is a list of sessions with no stated reason for being there.
		if mt, ok := matches[s.ID]; ok && mt.Kind != "" && mt.Kind != "title" {
			s.Title = mt.Kind + ": " + mt.Snippet
		}
		d := decorFor(view, i)
		if query != "" {
			// A search folds nothing and z does nothing in one, so a result
			// carries no fold marker — and no count, which would be of the
			// agents that matched rather than of the agents it has.
			d.run = nil
		}
		line := formatSessionRow(s, width, d)

		if i == cursor {
			b.WriteString(selectedStyle.Render("▸ " + line))
		} else {
			b.WriteString(normalStyle.Render("  " + line))
		}
		b.WriteString("\n")
	}

	// Scroll indicator
	if len(sessions) > listHeight {
		pct := float64(cursor+1) / float64(len(sessions)) * 100
		b.WriteString(mutedStyle.Render(fmt.Sprintf("\n  [%d/%d %.0f%%]", cursor+1, len(sessions), pct)))
		b.WriteString("\n")
	}

	return b.String()
}

// nestConnector is the tree joint drawn before a subagent's marker, or "" for
// a row that stands on its own.
func nestConnector(sessions []session.SessionInfo, i int) string {
	if !session.IsNestedUnder(sessions, i) {
		return ""
	}
	if session.IsLastChild(sessions, i) {
		return "└─"
	}
	return "├─"
}

// rowDecor is what a row shows beyond its own SessionInfo.
type rowDecor struct {
	connector string              // "├─", "└─" or ""
	run       *session.RunSummary // set on a parent that has agents
}

// decorFor is the decoration for view.Rows[i]: a child's connector, or the run
// a parent heads.
func decorFor(view session.ListView, i int) rowDecor {
	d := rowDecor{connector: nestConnector(view.Rows, i)}
	if d.connector == "" {
		if run, ok := view.Runs[view.Rows[i].ID]; ok {
			d.run = &run
		}
	}
	return d
}

// agentCount is the header's note of how many agents the list holds, or "" for
// none. It is one function because the sessions list and the project view have
// to say it the same way.
func agentCount(n int) string {
	switch {
	case n <= 0:
		return ""
	case n == 1:
		return "◦ 1 agent"
	}
	return fmt.Sprintf("◦ %d agents", n)
}

// sourceMarker is the one-column glyph for a source. Every glyph is width 1;
// ✦ U+2726 and ▪ U+25AA are also not ambiguous-width, unlike ● and ◈, which
// were already on screen before that rule existed.
//
// The shapes have to differ, not just the code points, and that is checked by
// looking at a recording rather than by reasoning about code points. ⬢ U+2B22
// was the first choice for Copilot and renders as a slightly flattened circle;
// ✚ U+271A was the first for pi and is a four-armed cross, which beside ✦ is
// another four-armed glyph. Both were the same marker as their neighbour at
// the size these are actually read at.
//
// What is left is five different SHAPES: circle, star, diamond, square,
// triangle.
//
// It is one function because the session list and the project header have to
// agree: a marker that means OpenCode in one place and nothing in the other is
// worse than no marker.
func sourceMarker(source string) string {
	switch source {
	case "opencode":
		return "◈"
	case "codex":
		return "✦"
	case "copilot":
		return "▪"
	case "pi":
		return "▴"
	}
	return "●"
}

// sourceLegend names the markers in the list, with a count each.
//
// Only when there is more than one source. The marker column is one glyph wide
// and nothing else on screen says what a glyph means, so a mixed list needs
// the key — but a machine running one agent would get a legend that says only
// what every row already says.
func sourceLegend(sessions []session.SessionInfo) string {
	// Sessions, like the header beside it: an agent open under its parent is
	// part of that session, and counting its row made opening one group turn
	// "claude 10" into "claude 196".
	present := make(map[string]bool, len(sessions))
	for _, s := range sessions {
		present[s.ID] = true
	}

	counts := map[string]int{}
	for _, s := range sessions {
		if s.IsAgent && s.ParentSessionID != "" && present[s.ParentSessionID] {
			continue
		}
		src := s.Source
		if src == "" {
			src = "claude"
		}
		counts[src]++
	}
	if len(counts) < 2 {
		return ""
	}

	// A fixed order, so the legend does not reshuffle as sessions arrive.
	var parts []string
	for _, src := range []string{"claude", "codex", "copilot", "opencode"} {
		if n := counts[src]; n > 0 {
			parts = append(parts, fmt.Sprintf("%s %s %d", sourceMarker(src), src, n))
		}
	}
	return mutedStyle.Render(strings.Join(parts, "  "))
}

// formatSessionLine draws a row that heads no run: a session with no agents,
// or an agent under its parent.
func formatSessionLine(s session.SessionInfo, width int, connector string) string {
	return formatSessionRow(s, width, rowDecor{connector: connector})
}

func formatSessionRow(s session.SessionInfo, width int, d rowDecor) string {
	status := sourceMarker(s.Source)
	if s.Source == "" || s.Source == "claude" {
		if s.IsAgent {
			status = "◦"
		}
	}

	// The connector goes inside the status column rather than indenting the
	// row. The column is four wide and a marker is one, so "└─◦" fits without
	// moving anything to its right — every other column stays aligned, and the
	// row cannot grow past the width the caller allowed for it.
	status = d.connector + status

	// What the row counts. A folded parent stands for its whole run, and the
	// agents can cost more than the session that spawned them, so its figures
	// are the run's. Open, every row — the parent included — shows its own.
	//
	// AGO is the exception and is always the row's own: the list is sorted by
	// each session's own last update, so a folded row showing its newest
	// agent's "10s" sat beneath rows reading "5m".
	totalTokens := s.TotalTokens()
	cost := s.CostUSD
	tools := s.ToolCallCount
	edits := len(s.FilesWritten) + len(s.FilesCreated)
	added, removed := s.LinesAdded, s.LinesRemoved
	if d.run != nil {
		// + and - share the status column with the marker, for the reason the
		// connector does. ASCII, because ▸ is already the cursor.
		if d.run.Collapsed {
			status = "+" + status
			totalTokens = d.run.Tokens
			cost = d.run.CostUSD
			tools = d.run.ToolCalls
			edits = d.run.Edits
			added, removed = d.run.LinesAdded, d.run.LinesRemoved
		} else {
			status = "-" + status
		}
	}

	ago := timeAgo(s.LastUpdate)
	tokenStr := formatTokens(totalTokens)
	costStr := fmt.Sprintf("$%.4f", cost)

	// The ID is not worth a column: Claude's are random UUIDs and OpenCode's
	// share a long prefix, so a truncated one identified nothing. Show what the
	// session is instead — the full ID is on the summary view.
	label := s.Title
	if label == "" {
		label = s.ID
	}
	labelWidth := sessionLabelWidth(width)
	if d.run != nil {
		// The agent count sits at the right end of the label column, inside
		// it, so no column after it moves. When the column cannot hold both,
		// the count wins: the title is one of many, the count is why the row
		// is different.
		count := fmt.Sprintf("◦ %d", d.run.Agents)
		room := labelWidth - len([]rune(count)) - 1
		if room > 0 {
			label = fmt.Sprintf("%-*s %s", room, truncate(label, room), count)
		} else {
			label = truncateRunes(count, labelWidth)
		}
	} else {
		label = truncate(label, labelWidth)
	}

	// An agent under its parent leaves the project to the row above. Repeated
	// on every child it was 186 rows of the same name, which is what made a
	// nested list read as a flat one.
	project := s.ProjectName
	if d.connector != "" {
		project = ""
	}
	if len(project) > 18 {
		project = truncateRunes(project, 15) + "..."
	}

	toolStr := fmt.Sprintf("%d", tools)
	editStr := fmt.Sprintf("%d", edits)

	churnStr := mutedStyle.Render(fmt.Sprintf("%11s", "—"))
	if added > 0 || removed > 0 {
		churnStr = fmt.Sprintf("%s %s",
			diffAddStyle.Render(fmt.Sprintf("%+5d", added)),
			diffRemoveStyle.Render(fmt.Sprintf("%-5d", -removed)))
	}

	// The caller indents each row by two columns.
	row := fmt.Sprintf("%-4s  %-18s  %-*s  %7s  %9s  %8s  %5s  %5s  %s",
		status, project, labelWidth, label,
		ago, tokenStr, costStr, toolStr, editStr, churnStr)
	return truncateVisible(row, max(0, width-2))
}

// sessionFixedWidth is every column of the sessions list except the label,
// counting the two-space gutters and the leading indent.
const sessionFixedWidth = 85

// sessionLabelWidth gives the label whatever room the fixed columns leave,
// within bounds that keep it readable on a narrow terminal and from running
// away on a wide one.
func sessionLabelWidth(width int) int {
	w := width - sessionFixedWidth
	if w < 8 {
		return 8
	}
	if w > 60 {
		return 60
	}
	return w
}

func timeAgo(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		h := int(d.Hours())
		m := int(d.Minutes()) % 60
		if h == 0 {
			return fmt.Sprintf("%dm", m)
		}
		return fmt.Sprintf("%dh%dm", h, m)
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
}

func formatTokens(n int) string {
	if n < 1000 {
		return fmt.Sprintf("%d", n)
	}
	if n < 1_000_000 {
		return fmt.Sprintf("%.1fk", float64(n)/1000)
	}
	return fmt.Sprintf("%.1fM", float64(n)/1_000_000)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
