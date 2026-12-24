// Package daily implements the copilot daily primitives (morning and evening routines).
package daily

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/rjfonseca/daneel/internal/config"
	"github.com/rjfonseca/daneel/internal/dream"
	"github.com/rjfonseca/daneel/internal/ops/backlog"
	"github.com/rjfonseca/daneel/internal/safefile"
)

// MorningReport captures the result of running the morning copilot primitive.
type MorningReport struct {
	Date              string            `json:"date"`
	FilePath          string            `json:"file_path"`
	Created           bool              `json:"created"`
	WindowStart       string            `json:"window_start,omitempty"`
	WindowEnd         string            `json:"window_end,omitempty"`
	DreamCyclesCount  int               `json:"dream_cycles_count"`
	EveningSummaries  []string          `json:"evening_summaries,omitempty"`
	ResolvedAlerts    []string          `json:"resolved_alerts,omitempty"`
	AutonomousActions []string          `json:"autonomous_actions"`
	InboxItems        []string          `json:"inbox_items"`
	Alerts            []string          `json:"alerts"`
	JiraAlerts        []JiraTicketAlert `json:"jira_alerts,omitempty"`
	Suggestions       []string          `json:"suggestions"`
	BacklogP0         []string          `json:"backlog_p0"`
	BacklogP1         []string          `json:"backlog_p1"`
	IngestedMeetings  []string          `json:"ingested_meetings,omitempty"`
}

// MorningOptions configures RunMorningWithOptions behavior.
type MorningOptions struct {
	DryRun bool
	Since  string
	Now    time.Time
}

// EveningReport captures the result of running the evening copilot primitive.
type EveningReport struct {
	Date            string             `json:"date"`
	FilePath        string             `json:"file_path"`
	Updated         bool               `json:"updated"`
	HoursByCategory map[string]float64 `json:"hours_by_category"`
	TotalHours      float64            `json:"total_hours"`
	JiraAlerts      []JiraTicketAlert  `json:"jira_alerts,omitempty"`
}

var (
	catRegex = regexp.MustCompile(`(?i)(?:\[([A-E])\]|\btempo-([A-E])\b)`)
	durRegex = regexp.MustCompile(`(?i)(?:^|[^\w.,])(\d+(?:[.,]\d+)?)\s*h(?:ours?|rs?)?(?:[^\w]|$)`)
)

// RunMorning scaffolds or updates daily/<date>.md with autonomous Dream Cycle handoff data,
// inbox triage items, active P0/P1 priorities, and ingested meetings.
func RunMorning(vaultRoot string, dateStr string, cfg *config.Config) (*MorningReport, error) {
	return RunMorningWithOptions(vaultRoot, dateStr, cfg, MorningOptions{})
}

// RunMorningWithOptions runs the morning copilot aggregation with explicit window/dry-run options.
func RunMorningWithOptions(vaultRoot string, dateStr string, cfg *config.Config, opts MorningOptions) (*MorningReport, error) {
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	if dateStr == "" || dateStr == "today" {
		dateStr = now.Format("2006-01-02")
	}

	ownerName := "Partner"
	if cfg != nil && strings.TrimSpace(cfg.Vault.Owner) != "" {
		ownerName = strings.Fields(strings.TrimSpace(cfg.Vault.Owner))[0]
	}

	// 1. Resolve cumulative window (since -> now) and aggregate ledger events
	since := dream.ResolveLastMorningHandoff(vaultRoot, dateStr, now)
	if strings.TrimSpace(opts.Since) != "" {
		parsed, err := parseSinceTimestamp(opts.Since)
		if err != nil {
			return nil, fmt.Errorf("invalid --since timestamp %q: %w", opts.Since, err)
		}
		since = parsed
	}

	agg, err := dream.AggregateHandoffWindow(vaultRoot, since, now)
	if err != nil {
		return nil, fmt.Errorf("aggregate handoff window: %w", err)
	}

	// Autonomous actions (cognitive closures, agent actions, resolved alerts, and REM summary)
	var autonomousActions []string
	var eveningSummaries []string
	for _, ev := range agg.EveningClosures {
		if strings.TrimSpace(ev.Summary) != "" {
			eveningSummaries = append(eveningSummaries, ev.Summary)
			autonomousActions = append(autonomousActions, fmt.Sprintf("Evening closure (%s): %s", ev.Date, ev.Summary))
		}
		for _, act := range ev.Actions {
			if strings.TrimSpace(act) != "" {
				autonomousActions = append(autonomousActions, act)
			}
		}
	}
	for _, ev := range agg.AgentActions {
		if strings.TrimSpace(ev.Summary) != "" {
			autonomousActions = append(autonomousActions, fmt.Sprintf("Agent action: %s", ev.Summary))
		}
		for _, act := range ev.Actions {
			if strings.TrimSpace(act) != "" {
				autonomousActions = append(autonomousActions, act)
			}
		}
	}
	if len(agg.ResolvedAlerts) > 0 {
		autonomousActions = append(autonomousActions, fmt.Sprintf("Resolved %d alert(s) in window: %s", len(agg.ResolvedAlerts), strings.Join(agg.ResolvedAlerts, "; ")))
	}
	if agg.DreamCyclesCount > 1 && !agg.UsedLegacyFallback {
		autonomousActions = append(autonomousActions, fmt.Sprintf("%d automated REM cycles (%s ➔ %s): %d files scanned, %d links fixed, %d broken links",
			agg.DreamCyclesCount, formatShortTime(agg.FirstDreamAt), formatShortTime(agg.LastDreamAt), agg.FilesScanned, agg.FixedLinksTotal, agg.BrokenLinksLatest))
	}
	if agg.FixedLinksTotal > 0 {
		autonomousActions = append(autonomousActions, fmt.Sprintf("%d WikiLinks healed into relative Markdown links", agg.FixedLinksTotal))
	}
	if len(agg.MissingMOCs) > 0 {
		autonomousActions = append(autonomousActions, fmt.Sprintf("%d notes synchronized into thematic MOCs", len(agg.MissingMOCs)))
	}
	if len(agg.SyncedPeople) > 0 {
		autonomousActions = append(autonomousActions, fmt.Sprintf("%d colleague timelines synchronized", len(agg.SyncedPeople)))
	}
	if agg.IngestedMeetingsTotal > 0 {
		autonomousActions = append(autonomousActions, fmt.Sprintf("%d meeting notes ingested into %s/", agg.IngestedMeetingsTotal, config.MeetingsDir(vaultRoot)))
	}
	if len(agg.Syntheses) > 0 {
		autonomousActions = append(autonomousActions, fmt.Sprintf("%d active synthesis note(s) induced", len(agg.Syntheses)))
	}

	// Deterministic Jira board hygiene alerts (Flagged first, then stale In Review)
	jiraAlerts := ScanActiveJiraAlerts(vaultRoot, cfg, now)
	var alerts []string
	alertSeen := make(map[string]bool)
	for _, ja := range jiraAlerts {
		if ja.Message != "" && !alertSeen[ja.Message] {
			alertSeen[ja.Message] = true
			alerts = append(alerts, ja.Message)
		}
	}
	for _, a := range agg.Alerts {
		if a != "" && !alertSeen[a] {
			alertSeen[a] = true
			alerts = append(alerts, a)
		}
	}

	// Suggestions
	suggestions := append([]string(nil), agg.Insights...)
	for _, q := range agg.HandoffQuestions {
		suggestions = append(suggestions, q.Question)
	}

	// Inbox items (actual filesystem + any pending notes logged by cognitive actions)
	var inboxItems []string
	inboxSeen := map[string]bool{}
	inboxDir := filepath.Join(vaultRoot, filepath.FromSlash(config.InboxDir(vaultRoot)))
	if entries, err := os.ReadDir(inboxDir); err == nil {
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".md") {
				inboxSeen[e.Name()] = true
				inboxItems = append(inboxItems, e.Name())
			}
		}
		sort.Strings(inboxItems)
	}
	for _, pending := range agg.InboxPending {
		if pending != "" && !inboxSeen[pending] {
			inboxSeen[pending] = true
			inboxItems = append(inboxItems, pending)
		}
	}

	// Backlog items
	var backlogP0 []string
	var backlogP1 []string
	if blReport, err := backlog.GetActiveBacklog(vaultRoot); err == nil && blReport != nil {
		for _, item := range blReport.Items {
			if !item.Completed {
				if strings.EqualFold(item.Priority, "P0") {
					backlogP0 = append(backlogP0, item.Raw)
				} else if strings.EqualFold(item.Priority, "P1") {
					backlogP1 = append(backlogP1, item.Raw)
				}
			}
		}
	}

	// Ingested meetings (canonical English or legacy Portuguese)
	var ingestedMeetings []string
	seenMeetings := make(map[string]bool)
	for _, absDir := range config.AllMeetingsDirs(vaultRoot) {
		relDir, _ := filepath.Rel(vaultRoot, absDir)
		relDir = filepath.ToSlash(relDir)
		if entries, err := os.ReadDir(absDir); err == nil {
			prefix := dateStr + "-"
			for _, e := range entries {
				if !e.IsDir() && strings.HasPrefix(e.Name(), prefix) && strings.HasSuffix(e.Name(), ".md") {
					rel := filepath.ToSlash(filepath.Join(relDir, e.Name()))
					if !seenMeetings[rel] {
						seenMeetings[rel] = true
						ingestedMeetings = append(ingestedMeetings, rel)
					}
				}
			}
		}
	}
	sort.Strings(ingestedMeetings)

	// 2. Build Handoff Block
	handoffBlock := buildHandoffBlock(ownerName, agg.WindowStart, agg.WindowEnd, autonomousActions, inboxItems, alerts, suggestions)

	dailyRel := config.DailyDir(vaultRoot)
	relPath := filepath.ToSlash(filepath.Join(dailyRel, dateStr+".md"))
	absDailyPath := filepath.Join(vaultRoot, filepath.FromSlash(dailyRel), dateStr+".md")

	rep := &MorningReport{
		Date:              dateStr,
		FilePath:          relPath,
		WindowStart:       agg.WindowStart,
		WindowEnd:         agg.WindowEnd,
		DreamCyclesCount:  agg.DreamCyclesCount,
		EveningSummaries:  eveningSummaries,
		ResolvedAlerts:    append([]string(nil), agg.ResolvedAlerts...),
		AutonomousActions: autonomousActions,
		InboxItems:        inboxItems,
		Alerts:            alerts,
		JiraAlerts:        jiraAlerts,
		Suggestions:       suggestions,
		BacklogP0:         backlogP0,
		BacklogP1:         backlogP1,
		IngestedMeetings:  ingestedMeetings,
	}

	if opts.DryRun {
		if _, statErr := os.Stat(absDailyPath); os.IsNotExist(statErr) {
			rep.Created = false
		}
		return rep, nil
	}

	// Check if daily note exists
	existingBytes, err := os.ReadFile(absDailyPath) //nolint:gosec // intentional
	if os.IsNotExist(err) {
		// New file
		rep.Created = true
		content := buildNewDailyContent(dateStr, handoffBlock, backlogP0, backlogP1, ingestedMeetings)
		if err := safefile.WriteFile(vaultRoot, absDailyPath, []byte(content), 0600); err != nil {
			return nil, fmt.Errorf("failed to write daily note: %w", err)
		}
		_ = dream.SaveHandoffState(vaultRoot, now, relPath)
		return rep, nil
	} else if err != nil {
		return nil, fmt.Errorf("failed to read daily note: %w", err)
	}

	// File exists
	rep.Created = false
	existingContent := string(existingBytes)
	if !strings.Contains(existingContent, "## 🤝 Copilot Handoff") && !strings.Contains(existingContent, "## 🤝 Handoff do Copiloto") {
		updatedContent := insertHandoffBlock(existingContent, handoffBlock)
		if err := safefile.WriteFile(vaultRoot, absDailyPath, []byte(updatedContent), 0600); err != nil {
			return nil, fmt.Errorf("failed to inject handoff block: %w", err)
		}
	}
	_ = dream.SaveHandoffState(vaultRoot, now, relPath)

	return rep, nil
}

// RunEvening reconciles explicit time annotations from the daily note body into YAML frontmatter.
func RunEvening(vaultRoot string, dateStr string, cfg *config.Config) (*EveningReport, error) {
	return RunEveningWithOptions(vaultRoot, dateStr, cfg, time.Now())
}

// RunEveningWithOptions reconciles daily telemetry and checks active Jira hygiene alerts relative to now.
func RunEveningWithOptions(vaultRoot string, dateStr string, cfg *config.Config, now time.Time) (*EveningReport, error) { //nolint:revive
	if now.IsZero() {
		now = time.Now()
	}
	if dateStr == "" || dateStr == "today" {
		dateStr = now.Format("2006-01-02")
	}

	dailyRel := config.DailyDir(vaultRoot)
	relPath := filepath.ToSlash(filepath.Join(dailyRel, dateStr+".md"))
	absDailyPath := filepath.Join(vaultRoot, filepath.FromSlash(dailyRel), dateStr+".md")

	data, err := os.ReadFile(absDailyPath) //nolint:gosec // intentional
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("daily log not found for %s", dateStr)
		}
		return nil, fmt.Errorf("failed to read daily log: %w", err)
	}

	content := string(data)
	var fmContent string
	var bodyContent string
	hasFM := false

	if strings.HasPrefix(content, "---") {
		rest := content[3:]
		if idx := strings.Index(rest, "\n---"); idx != -1 {
			fmContent = rest[:idx]
			bodyContent = strings.TrimPrefix(rest[idx+4:], "\n")
			hasFM = true
		} else {
			bodyContent = content
		}
	} else {
		bodyContent = content
	}

	hoursByCat := map[string]float64{
		"A": 0,
		"B": 0,
		"C": 0,
		"D": 0,
		"E": 0,
	}
	var totalHours float64

	lines := strings.Split(bodyContent, "\n")
	for _, line := range lines {
		catMatch := catRegex.FindStringSubmatch(line)
		if len(catMatch) == 0 {
			continue
		}
		cat := catMatch[1]
		if cat == "" {
			cat = catMatch[2]
		}
		cat = strings.ToUpper(cat)

		durMatch := durRegex.FindStringSubmatch(line)
		if len(durMatch) < 2 {
			continue
		}
		durStr := strings.ReplaceAll(durMatch[1], ",", ".")
		h, err := strconv.ParseFloat(durStr, 64)
		if err != nil || h <= 0 {
			continue
		}
		hoursByCat[cat] += h
		totalHours += h
	}

	rep := &EveningReport{
		Date:            dateStr,
		FilePath:        relPath,
		HoursByCategory: hoursByCat,
		TotalHours:      totalHours,
		JiraAlerts:      ScanActiveJiraAlerts(vaultRoot, cfg, now),
	}

	if totalHours > 0 {
		rep.Updated = true
		newContent := updateFrontmatterTimeKeys(content, hoursByCat)
		if err := safefile.WriteFile(vaultRoot, absDailyPath, []byte(newContent), 0600); err != nil {
			return nil, fmt.Errorf("failed to update daily log frontmatter: %w", err)
		}
	} else {
		rep.Updated = false
		if hasFM {
			var rawFM map[string]interface{}
			if err := yaml.Unmarshal([]byte(fmContent), &rawFM); err == nil {
				rep.HoursByCategory["A"] = config.LookupArchetypeHours(rawFM, "A_Strategic")
				rep.HoursByCategory["B"] = config.LookupArchetypeHours(rawFM, "B_LocalImpact")
				rep.HoursByCategory["C"] = config.LookupArchetypeHours(rawFM, "C_GlueWork")
				rep.HoursByCategory["D"] = config.LookupArchetypeHours(rawFM, "D_LowImpact")
				rep.HoursByCategory["E"] = config.LookupArchetypeHours(rawFM, "E_Overhead")
				rep.TotalHours = rep.HoursByCategory["A"] + rep.HoursByCategory["B"] + rep.HoursByCategory["C"] + rep.HoursByCategory["D"] + rep.HoursByCategory["E"]
			}
		}
	}

	if rep.Updated {
		_ = dream.AppendHandoffEvent(vaultRoot, dream.HandoffEvent{
			Kind:      dream.HandoffKindEveningClosure,
			Timestamp: time.Now().Format(time.RFC3339),
			Date:      dateStr,
			Summary:   fmt.Sprintf("Evening telemetry reconciliation: %.2fh tracked", rep.TotalHours),
			Actions: []string{
				fmt.Sprintf("Reconciled %.2fh ([A] %.2fh, [B] %.2fh, [C] %.2fh, [D] %.2fh, [E] %.2fh)",
					rep.TotalHours, hoursByCat["A"], hoursByCat["B"], hoursByCat["C"], hoursByCat["D"], hoursByCat["E"]),
			},
		})
	}

	return rep, nil
}

func buildHandoffBlock(ownerName, windowStart, windowEnd string, autonomousActions, inboxItems, alerts, suggestions []string) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "## 🤝 Copilot Handoff (Daneel ➔ %s)\n\n", ownerName)
	if windowStart != "" && windowEnd != "" {
		fmt.Fprintf(&sb, "> **Window:** `%s` ➔ `%s`\n\n", windowStart, windowEnd)
	}

	sb.WriteString("### 🤖 Autonomous Decisions & Self-Healing\n")
	if len(autonomousActions) > 0 {
		for _, act := range autonomousActions {
			fmt.Fprintf(&sb, "- %s\n", act)
		}
	} else {
		sb.WriteString("- No corrective actions required in the last cycle.\n")
	}
	sb.WriteString("\n")

	sb.WriteString("### 📥 Inbox Items Requiring Human Decision\n")
	if len(inboxItems) > 0 {
		for _, item := range inboxItems {
			fmt.Fprintf(&sb, "- [ ] `%s`\n", item)
		}
	} else {
		sb.WriteString("- No pending items in inbox.\n")
	}
	sb.WriteString("\n")

	sb.WriteString("### ⚠️ Positronic Core Alerts\n")
	if len(alerts) > 0 {
		for _, alert := range alerts {
			fmt.Fprintf(&sb, "- %s\n", alert)
		}
	} else {
		sb.WriteString("- Positronic stability nominal (zero alerts).\n")
	}
	sb.WriteString("\n")

	sb.WriteString("### 💡 Metacognition Suggestions\n")
	if len(suggestions) > 0 {
		for _, sug := range suggestions {
			fmt.Fprintf(&sb, "- %s\n", sug)
		}
	} else {
		sb.WriteString("- No pending suggestions.\n")
	}

	return strings.TrimRight(sb.String(), "\n")
}

func buildNewDailyContent(dateStr, handoffBlock string, p0, p1, meetings []string) string {
	var sb strings.Builder
	sb.WriteString("---\n")
	sb.WriteString("type: daily\n")
	fmt.Fprintf(&sb, "date: %s\n", dateStr)
	sb.WriteString("time-A_Strategic: 0\n")
	sb.WriteString("time-B_LocalImpact: 0\n")
	sb.WriteString("time-C_GlueWork: 0\n")
	sb.WriteString("time-D_LowImpact: 0\n")
	sb.WriteString("time-E_Overhead: 0\n")
	sb.WriteString("tags: [daily]\n")
	sb.WriteString("---\n\n")

	fmt.Fprintf(&sb, "# 📅 Daily Log — %s\n\n", dateStr)
	sb.WriteString(handoffBlock)
	sb.WriteString("\n\n")

	sb.WriteString("## 🎯 Daily Focus & Priorities\n")
	for _, item := range p0 {
		fmt.Fprintf(&sb, "- [ ] %s\n", item)
	}
	for _, item := range p1 {
		fmt.Fprintf(&sb, "- [ ] %s\n", item)
	}
	sb.WriteString("\n")

	sb.WriteString("## 🗓️ Meetings & Alignments\n")
	for _, m := range meetings {
		fmt.Fprintf(&sb, "- [ ] [%s](../%s)\n", m, m)
	}
	sb.WriteString("\n")

	sb.WriteString("## ⏱️ Time Notes & Activity Log\n\n")
	sb.WriteString("## 🧠 Knowledge & Discoveries\n")

	return sb.String()
}

func insertHandoffBlock(content, handoffBlock string) string {
	lines := strings.Split(content, "\n")
	h1Idx := -1
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "# ") {
			h1Idx = i
			break
		}
	}

	if h1Idx != -1 {
		result := make([]string, 0, len(lines)+3)
		result = append(result, lines[:h1Idx+1]...)
		result = append(result, "", handoffBlock, "")
		result = append(result, lines[h1Idx+1:]...)
		return strings.Join(result, "\n")
	}

	if strings.HasPrefix(content, "---") {
		rest := content[3:]
		if idx := strings.Index(rest, "\n---"); idx != -1 {
			endFM := 3 + idx + 4
			return content[:endFM] + "\n\n" + handoffBlock + "\n" + content[endFM:]
		}
	}

	return handoffBlock + "\n\n" + content
}

func updateFrontmatterTimeKeys(content string, hours map[string]float64) string {
	canonicalKeys := map[string]string{
		"A": "time-A_Strategic",
		"B": "time-B_LocalImpact",
		"C": "time-C_GlueWork",
		"D": "time-D_LowImpact",
		"E": "time-E_Overhead",
	}
	legacyKeys := map[string]string{
		"A": "tempo-A_Estrategico",
		"B": "tempo-B_ImpactoLocal",
		"C": "tempo-C_GlueWork",
		"D": "tempo-D_LowImpact",
		"E": "tempo-E_Overhead",
	}
	order := []string{"A", "B", "C", "D", "E"}
	updated := map[string]bool{}

	if strings.HasPrefix(content, "---") {
		rest := content[3:]
		idx := strings.Index(rest, "\n---")
		if idx != -1 {
			fmText := rest[:idx]
			closingAndBody := rest[idx:]

			lines := strings.Split(fmText, "\n")
			for i, line := range lines {
				trimmed := strings.TrimSpace(line)
				for _, cat := range order {
					canonKey := canonicalKeys[cat]
					legKey := legacyKeys[cat]
					re := regexp.MustCompile(fmt.Sprintf(`^(%s|%s|time-%s|tempo-%s)\s*:.*$`,
						regexp.QuoteMeta(canonKey), regexp.QuoteMeta(legKey), cat, cat))
					if m := re.FindStringSubmatch(trimmed); len(m) > 1 {
						// Preserve legacy key name in place if the note already uses tempo-*,
						// otherwise write canonical English time-*.
						targetKey := canonKey
						if strings.HasPrefix(m[1], "tempo-") {
							targetKey = m[1]
						}
						lines[i] = fmt.Sprintf("%s: %s", targetKey, formatHourValue(hours[cat]))
						updated[cat] = true
						break
					}
				}
			}

			for _, cat := range order {
				if !updated[cat] {
					lines = append(lines, fmt.Sprintf("%s: %s", canonicalKeys[cat], formatHourValue(hours[cat])))
				}
			}

			return "---" + strings.Join(lines, "\n") + closingAndBody
		}
	}

	var sb strings.Builder
	sb.WriteString("---\n")
	for _, cat := range order {
		fmt.Fprintf(&sb, "%s: %s\n", canonicalKeys[cat], formatHourValue(hours[cat]))
	}
	sb.WriteString("---\n\n")
	sb.WriteString(content)
	return sb.String()
}

func formatHourValue(h float64) string {
	return strconv.FormatFloat(h, 'f', -1, 64)
}

func parseSinceTimestamp(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02"} {
		if layout == time.RFC3339Nano || layout == time.RFC3339 {
			if t, err := time.Parse(layout, raw); err == nil {
				return t, nil
			}
		} else {
			if t, err := time.ParseInLocation(layout, raw, time.Local); err == nil {
				return t, nil
			}
		}
	}
	return time.Time{}, fmt.Errorf("expected RFC3339 or YYYY-MM-DD HH:MM")
}

func formatShortTime(ts string) string {
	if t, err := time.Parse(time.RFC3339, ts); err == nil {
		return t.Format("2006-01-02 15:04")
	}
	return ts
}
