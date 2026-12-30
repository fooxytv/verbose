package ui

import (
	"fmt"
	"strings"

	"github.com/fooxytv/verbose/pkg/session"
)

// projectMarkers is one glyph per tool that worked in this project, in the
// order Sources is sorted, so the header reads the same way every time.
func projectMarkers(proj *session.ProjectInfo) string {
	var b strings.Builder
	for _, src := range proj.Sources {
		b.WriteString(sourceMarker(src))
	}
	return b.String()
}

// projectSourceLine spells the markers out with a session count each, which is
// what distinguishes "a Codex scratch directory with one thread in it" from a
// project that has been worked in for weeks.
func projectSourceLine(proj *session.ProjectInfo) string {
	parts := make([]string, 0, len(proj.Sources))
	for _, src := range proj.Sources {
		parts = append(parts, fmt.Sprintf("%s %s %d",
			sourceMarker(src), src, proj.SourceSessions[src]))
	}
	return strings.Join(parts, mutedStyle.Render("  ·  "))
}

// renderProjectView renders the project-level view with memory, stats, and session list.
//
// view is the project's sessions folded, the way the sessions list folds them:
// proj.Sessions is its rows, and its counts are what "Sessions" means here.
func renderProjectView(proj *session.ProjectInfo, view session.ListView,
	scroll, cursor, width, height int) string {
	var lines []string

	// Header. The markers say which tools worked here, because a project is a
	// DIRECTORY and more than one agent can work in the same one.
	header := fmt.Sprintf(" Project: %s", proj.ProjectName)
	if m := projectMarkers(proj); m != "" {
		header += "  " + m
	}
	lines = append(lines, headerStyle.Render(header))
	dirLabel := proj.CWD
	if dirLabel == "" {
		dirLabel = proj.ProjectDir
	}
	lines = append(lines, "  "+dimStyle.Render(dirLabel))
	lines = append(lines, mutedStyle.Render(strings.Repeat("─", min(width, 100))))
	lines = append(lines, "")

	// Stats section
	lines = append(lines, sectionHeader("Stats"))
	// Sessions, not transcripts: an agent's file is part of the session that
	// spawned it, and counting it made one session with 186 agents read as 187.
	sessionCount := fmt.Sprintf("%d", view.Sessions)
	if n := agentCount(view.Agents); n != "" {
		sessionCount += "  " + mutedStyle.Render(n)
	}
	lines = append(lines, fieldLine("Sessions", sessionCount))
	if s := projectSourceLine(proj); s != "" {
		lines = append(lines, fieldLine("Sources", s))
	}
	if !proj.FirstSession.IsZero() {
		lines = append(lines, fieldLine("First Session", proj.FirstSession.Format("2006-01-02 15:04")))
	}
	if !proj.LastSession.IsZero() {
		lines = append(lines, fieldLine("Last Session", proj.LastSession.Format("2006-01-02 15:04")))
	}
	lines = append(lines, fieldLine("Total Cost", costStyle.Render(fmt.Sprintf("$%.4f", proj.TotalCostUSD))))

	totalTokens := proj.TotalTokens()
	lines = append(lines, fieldLine("Total Tokens", tokenStyle.Render(formatTokensComma(totalTokens))))

	// Only when there is a split to show. A project of Codex threads has a
	// real total and no breakdown, and four rows of zero read as a bug.
	breakdown := proj.TotalInputTokens + proj.TotalOutputTokens +
		proj.TotalCacheReadTokens + proj.TotalCacheWriteTokens
	if breakdown > 0 {
		lines = append(lines, fieldLine("  Input", formatTokensComma(proj.TotalInputTokens)))
		lines = append(lines, fieldLine("  Output", formatTokensComma(proj.TotalOutputTokens)))
		lines = append(lines, fieldLine("  Cache Read", formatTokensComma(proj.TotalCacheReadTokens)))
		lines = append(lines, fieldLine("  Cache Write", formatTokensComma(proj.TotalCacheWriteTokens)))
	}

	// Token bar — gated on the breakdown for the same reason as the rows.
	if breakdown > 0 {
		info := session.SessionInfo{
			InputTokens:      proj.TotalInputTokens,
			OutputTokens:     proj.TotalOutputTokens,
			CacheReadTokens:  proj.TotalCacheReadTokens,
			CacheWriteTokens: proj.TotalCacheWriteTokens,
		}
		lines = append(lines, "")
		lines = append(lines, renderTokenBar(info, min(width-6, 60)))
	}

	lines = append(lines, fieldLine("Tool Calls", fmt.Sprintf("%d", proj.TotalToolCalls)))
	lines = append(lines, fieldLine("User Prompts", fmt.Sprintf("%d", proj.TotalUserPrompts)))
	lines = append(lines, fieldLine("Code Churn", fmt.Sprintf("%s  %s",
		diffAddStyle.Render(fmt.Sprintf("+%d", proj.TotalLinesAdded)),
		diffRemoveStyle.Render(fmt.Sprintf("-%d", proj.TotalLinesRemoved)))))
	if proj.TotalSubagentCalls > 0 {
		lines = append(lines, fieldLine("Subagents", agentStyle.Render(fmt.Sprintf("%d dispatched", proj.TotalSubagentCalls))))
	}
	if proj.TotalErrors > 0 {
		lines = append(lines, fieldLine("Failed Ops", toolErrorStyle.Render(fmt.Sprintf("%d", proj.TotalErrors))))
	}
	if proj.TotalInterruptions > 0 {
		lines = append(lines, fieldLine("Interrupted", toolErrorStyle.Render(fmt.Sprintf("%d", proj.TotalInterruptions))))
	}
	if proj.TotalDenials > 0 {
		lines = append(lines, fieldLine("Denied by User", toolErrorStyle.Render(fmt.Sprintf("%d", proj.TotalDenials))))
	}
	lines = append(lines, "")

	// Per-tool breakdown across the whole project
	if len(proj.ToolCounts) > 0 {
		lines = append(lines, sectionHeader("Operations by Tool"))
		lines = append(lines, renderToolBreakdown(proj.ToolCounts, min(width-24, 40))...)
		lines = append(lines, "")
	}

	// Most-edited files
	if len(proj.MostEditedFiles) > 0 {
		lines = append(lines, sectionHeader("Most-Edited Files"))
		for _, f := range proj.MostEditedFiles {
			lines = append(lines, fmt.Sprintf("    %s %s %s  %s",
				toolUseStyle.Render(fmt.Sprintf("%3dx", f.Count)),
				diffAddStyle.Render(fmt.Sprintf("%+6d", f.LinesAdded)),
				diffRemoveStyle.Render(fmt.Sprintf("%-6d", -f.LinesRemoved)),
				normalStyle.Render(shortPath(f.Path, proj.CWD))))
		}
		lines = append(lines, "")
	}

	// MEMORY.md section
	lines = append(lines, sectionHeader("Project Memory"))
	if proj.Memory != "" {
		lines = append(lines, "")
		for _, l := range strings.Split(proj.Memory, "\n") {
			lines = append(lines, "  "+normalStyle.Render(truncateRunes(l, width-4)))
		}
	} else {
		lines = append(lines, "  "+dimStyle.Render("No project memory found."))
	}
	lines = append(lines, "")

	// Sessions list
	lines = append(lines, mutedStyle.Render(strings.Repeat("─", min(width, 100))))
	listHeader := sectionHeader(fmt.Sprintf("Sessions (%d)", view.Sessions))
	if n := agentCount(view.Agents); n != "" {
		listHeader += "  " + mutedStyle.Render(n)
	}
	lines = append(lines, listHeader)
	lines = append(lines, "")

	for i, s := range view.Rows {
		line := formatSessionRow(s, width-4, decorFor(view, i))
		if i == cursor {
			lines = append(lines, selectedStyle.Render("▸ "+line))
		} else {
			lines = append(lines, normalStyle.Render("  "+line))
		}
	}

	// Apply scroll window
	visibleHeight := height - 3
	if visibleHeight < 1 {
		visibleHeight = 1
	}
	if scroll > len(lines)-visibleHeight {
		scroll = max(0, len(lines)-visibleHeight)
	}
	if scroll < 0 {
		scroll = 0
	}
	end := scroll + visibleHeight
	if end > len(lines) {
		end = len(lines)
	}
	visible := lines[scroll:end]

	return strings.Join(visible, "\n")
}
