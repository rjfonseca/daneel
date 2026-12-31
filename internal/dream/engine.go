//nolint:revive,misspell // package comment not required
package dream

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/rjfonseca/daneel/internal/safefile"

	"gopkg.in/yaml.v3"

	"github.com/rjfonseca/daneel/internal/config"
	"github.com/rjfonseca/daneel/internal/ops/meetings"
	"github.com/rjfonseca/daneel/internal/ops/workspace"
	"github.com/rjfonseca/daneel/internal/routine"
	"github.com/rjfonseca/daneel/internal/telemetry"
	"github.com/rjfonseca/daneel/internal/toon"
	"github.com/rjfonseca/daneel/internal/vault"
)

// HandoffQuestion represents an interactive or strategic handoff prompt.
type HandoffQuestion struct {
	Topic    string `json:"topic"`
	Type     string `json:"type"`
	Question string `json:"question"`
	Context  string `json:"context,omitempty"`
}

// FullDreamReport contains all synthesized data from all 3 cognitive layers.
type FullDreamReport struct {
	Date                  string                     `json:"date"`
	GeneratedAt           string                     `json:"generated_at"`
	TotalFilesScanned     int                        `json:"total_files_scanned"`
	FixedLinksCount       int                        `json:"fixed_links_count"`
	BrokenLinksCount      int                        `json:"broken_links_count"`
	MissingMOCs           []string                   `json:"missing_mocs"`
	DenseCategories       []DenseCategory            `json:"dense_categories"`
	DailyTelemetry        map[string]interface{}     `json:"daily_telemetry,omitempty"`
	TemporalAnalysis      *TemporalWindowData        `json:"temporal_analysis"`
	StrategicRadar        *StrategicRadar            `json:"strategic_radar"`
	SyncedPeople          []string                   `json:"synced_people"`
	WorkspaceSummary      *workspace.WorkspaceReport `json:"workspace_summary,omitempty"`
	IngestedMeetingsCount int                        `json:"ingested_meetings_count"`
	InboxTriaged          []InboxTriageItem          `json:"inbox_triaged"`
	RecentSessions        []SessionLogTriage         `json:"recent_sessions,omitempty"`
	EmergingConcepts      []EmergingConcept          `json:"emerging_concepts"`
	BacklogP0             []string                   `json:"backlog_p0"`
	BacklogP1             []string                   `json:"backlog_p1"`
	HandoffQuestions      []HandoffQuestion          `json:"handoff_questions"`
	Metacognition         *MetacognitiveReport       `json:"metacognition,omitempty"`
}

// FormatReportTOON serializes key cognitive dream triage layers into compact TOON tables.
func FormatReportTOON(rep *FullDreamReport) string {
	if rep == nil {
		return ""
	}
	var sb strings.Builder

	summaryHeaders := []string{"date", "files_scanned", "fixed_links", "broken_links", "ingested_meetings"}
	summaryRows := [][]string{
		{
			rep.Date,
			strconv.Itoa(rep.TotalFilesScanned),
			strconv.Itoa(rep.FixedLinksCount),
			strconv.Itoa(rep.BrokenLinksCount),
			strconv.Itoa(rep.IngestedMeetingsCount),
		},
	}
	sb.WriteString(toon.EncodeTabular("dream_summary", summaryHeaders, summaryRows))
	sb.WriteString("\n")

	if len(rep.DenseCategories) > 0 {
		catHeaders := []string{"category", "count", "suggestion"}
		catRows := make([][]string, len(rep.DenseCategories))
		for i, c := range rep.DenseCategories {
			catRows[i] = []string{c.Category, strconv.Itoa(c.Count), c.Suggestion}
		}
		sb.WriteString(toon.EncodeTabular("dense_categories", catHeaders, catRows))
		sb.WriteString("\n")
	}

	if len(rep.InboxTriaged) > 0 {
		inboxHeaders := []string{"file", "score", "suggested_category"}
		inboxRows := make([][]string, len(rep.InboxTriaged))
		for i, item := range rep.InboxTriaged {
			inboxRows[i] = []string{item.File, strconv.Itoa(item.Score), item.SuggestedCategory}
		}
		sb.WriteString(toon.EncodeTabular("inbox_triaged", inboxHeaders, inboxRows))
		sb.WriteString("\n")
	}

	if len(rep.EmergingConcepts) > 0 {
		conceptHeaders := []string{"title", "context"}
		conceptRows := make([][]string, len(rep.EmergingConcepts))
		for i, c := range rep.EmergingConcepts {
			conceptRows[i] = []string{c.Title, c.Context}
		}
		sb.WriteString(toon.EncodeTabular("emerging_concepts", conceptHeaders, conceptRows))
		sb.WriteString("\n")
	}

	if len(rep.HandoffQuestions) > 0 {
		qHeaders := []string{"topic", "type", "question"}
		qRows := make([][]string, len(rep.HandoffQuestions))
		for i, q := range rep.HandoffQuestions {
			qRows[i] = []string{q.Topic, q.Type, q.Question}
		}
		sb.WriteString(toon.EncodeTabular("handoff_questions", qHeaders, qRows))
	}

	return strings.TrimSpace(sb.String()) + "\n"
}

// DreamEngine coordinates the 5-layer cognitive REM cycle.
type DreamEngine struct { //nolint:revive
	vaultRoot  string
	synthesize bool
	force      bool
}

// NewDreamEngine creates a new dream cycle engine.
func NewDreamEngine(vaultRoot string) *DreamEngine {
	return &DreamEngine{vaultRoot: vaultRoot, synthesize: true}
}

// SetSynthesize enables or disables Phase 5 knowledge synthesis induction.
func (e *DreamEngine) SetSynthesize(enabled bool) *DreamEngine {
	e.synthesize = enabled
	return e
}

// SetForce enables or disables full-scan mode, bypassing incremental watermarks.
func (e *DreamEngine) SetForce(force bool) *DreamEngine {
	e.force = force
	return e
}

// RunFullCycle executes the complete 3-layer autonomous consolidation.
func (e *DreamEngine) RunFullCycle(targetDate string, autoFix bool, dryRun bool) (*FullDreamReport, error) {
	if targetDate == "" {
		targetDate = time.Now().Format("2006-01-02")
	}

	learnings := LoadLearnings(e.vaultRoot)

	report := &FullDreamReport{
		Date:             targetDate,
		GeneratedAt:      time.Now().Format(time.RFC3339),
		MissingMOCs:      []string{},
		DenseCategories:  []DenseCategory{},
		SyncedPeople:     []string{},
		InboxTriaged:     []InboxTriageItem{},
		EmergingConcepts: []EmergingConcept{},
		BacklogP0:        []string{},
		BacklogP1:        []string{},
		HandoffQuestions: []HandoffQuestion{},
	}

	// 1. Layer 1: Deterministic Graph Hygiene (Links, MOCs, Workspace)
	startPhase1 := time.Now()

	if autoFix && !dryRun {
		proc := meetings.NewProcessor(e.vaultRoot)
		if ingRep, err := proc.ProcessInbox(true); err == nil && ingRep != nil {
			report.IngestedMeetingsCount = ingRep.TotalProcessed
		}
	}

	targetMap := make(map[string]string)
	notes, err := vault.ScanVaultIncremental(e.vaultRoot, []string{"notes", "meta", "daily", "inbox", "sources"}, e.force)
	if err == nil {
		report.TotalFilesScanned = len(notes)
		for _, n := range notes {
			base := strings.TrimSuffix(filepath.Base(n.RelPath), ".md")
			targetMap[base] = n.RelPath
			targetMap[vault.NormalizeText(base)] = n.RelPath
			targetMap[vault.NormalizeText(n.Title)] = n.RelPath
			targetMap[n.RelPath] = n.RelPath
		}

		var brokenLinkDetails []string
		wikiLinkRegex := regexp.MustCompile(`\[\[([^\]|]+)(?:\|([^\]]+))?\]\]`)
		for _, n := range notes {
			if !strings.HasPrefix(n.RelPath, "notes/") && !strings.HasPrefix(n.RelPath, "public/") {
				continue
			}

			if n.Content == "" {
				hasWikiLink := false
				for _, link := range n.Links {
					if link.IsWikiLink {
						hasWikiLink = true
						break
					}
				}
				if !hasWikiLink {
					continue
				}

				data, err := os.ReadFile(n.AbsPath)
				if err != nil {
					continue
				}
				n.Content = string(data)
			}

			modified := false
			sourceDirRel := filepath.Dir(n.RelPath)

			newContent := wikiLinkRegex.ReplaceAllStringFunc(n.Content, func(match string) string {
				m := wikiLinkRegex.FindStringSubmatch(match)
				if len(m) < 2 {
					return match
				}
				targetName := strings.TrimSpace(m[1])
				label := targetName
				if len(m) > 2 && m[2] != "" {
					label = strings.TrimSpace(m[2])
				}

				normTarget := vault.NormalizeText(targetName)
				targetRelPath, found := targetMap[normTarget]
				if !found {
					targetRelPath, found = targetMap[targetName]
				}

				if found {
					relToSource, err := filepath.Rel(sourceDirRel, targetRelPath)
					if err == nil {
						relToSource = filepath.ToSlash(relToSource)
						modified = true
						report.FixedLinksCount++
						return fmt.Sprintf("[%s](%s)", label, relToSource)
					}
				} else {
					report.BrokenLinksCount++
					brokenLinkDetails = append(brokenLinkDetails, fmt.Sprintf("In %s: %s", filepath.Base(n.RelPath), targetName))
				}
				return match
			})

			if modified && !dryRun && autoFix {
				if err := safefile.WriteFile(e.vaultRoot, n.AbsPath, []byte(newContent), 0600); err != nil {
					return report, fmt.Errorf("save repaired note: %w", err)
				}
			}
		}

		if report.BrokenLinksCount > 0 {
			contextStr := strings.Join(brokenLinkDetails, "\n")
			if len(contextStr) > 500 {
				contextStr = contextStr[:497] + "..."
			}
			report.HandoffQuestions = append(report.HandoffQuestions, HandoffQuestion{
				Topic:    "Broken Links",
				Type:     "graph_hygiene",
				Question: fmt.Sprintf("Found %d broken links. Would you like to review and fix them?", report.BrokenLinksCount),
				Context:  contextStr,
			})
		}
	}

	// Sync MOCs
	missingMOCs, err := SyncMOCs(e.vaultRoot, autoFix && !dryRun)
	if err != nil {
		return report, err
	}
	report.MissingMOCs = missingMOCs

	// Graph Density Audit
	denseCats, _ := AuditGraphDensity(e.vaultRoot)
	report.DenseCategories = denseCats

	// Workspace Cataloging
	wsCfg, _ := config.LoadConfig(e.vaultRoot, "", false)
	workRoot := ""
	if wsCfg != nil {
		workRoot = wsCfg.GetWorkDir()
	}
	wsScanner := workspace.NewScanner(workRoot, e.vaultRoot)
	wsRep, err := wsScanner.Scan(false)
	if err == nil {
		report.WorkspaceSummary = wsRep
		if autoFix && !dryRun {
			mocContent := wsScanner.GenerateMOCContent(wsRep)
			if err := safefile.WriteFile(e.vaultRoot, wsRep.MOCFilePath, []byte(mocContent), 0600); err != nil {
				return report, fmt.Errorf("save workspace catalog: %w", err)
			}
		}
	}
	p1Duration := time.Since(startPhase1)

	// 2. Layer 2: Strategic Radar & Staff Drift
	startPhase2 := time.Now()
	// Daily Telemetry
	dailyFile := filepath.Join(e.vaultRoot, filepath.FromSlash(config.DailyDir(e.vaultRoot)), targetDate+".md")
	if data, err := os.ReadFile(dailyFile); err == nil { //nolint:gosec // intentional
		fmRegex := regexp.MustCompile(`(?s)^---\s*\n(.*?)\n---\s*\n`)
		if m := fmRegex.FindStringSubmatch(string(data)); len(m) > 1 {
			var rawFM map[string]interface{}
			if err := yaml.Unmarshal([]byte(m[1]), &rawFM); err == nil {
				cfg, _ := config.LoadConfig(e.vaultRoot, "", false)
				archetypes := cfg.GetTaxonomyArchetypes()

				report.DailyTelemetry = make(map[string]interface{})
				report.DailyTelemetry["file"] = fmt.Sprintf("daily/%s.md", targetDate)

				totalH := 0.0
				for _, arch := range archetypes {
					t := config.LookupArchetypeHours(rawFM, arch.ID)
					report.DailyTelemetry[arch.ID] = t
					totalH += t
				}
				report.DailyTelemetry["total_hours"] = roundFloat(totalH, 1)
			}
		}
	}

	// 7-day Temporal Analysis
	tempAnalysis, _ := AnalyzeTemporalWindow(e.vaultRoot, targetDate, 7)
	report.TemporalAnalysis = tempAnalysis

	// Sync People interactions
	if autoFix && !dryRun {
		syncedPeople, err := SyncPeopleInteractionsFromDaily(e.vaultRoot, targetDate)
		if err != nil {
			return report, err
		}
		report.SyncedPeople = syncedPeople
	}
	p2Duration := time.Since(startPhase2)

	// 3. Layer 3: Triage, Handoff & Memory
	startPhase3 := time.Now()
	// Inbox Triage & Agent Session Ingestion
	inboxTriaged := TriageInboxItems(e.vaultRoot, learnings)
	report.InboxTriaged = inboxTriaged
	report.RecentSessions = TriageSessionLogs(e.vaultRoot)

	// Emerging Concepts
	emerging := DiscoverEmergingConcepts(e.vaultRoot, targetDate)
	report.EmergingConcepts = emerging

	// Strategic Radar
	stratRadar := CrossSynthesizeTechBusiness(e.vaultRoot, targetDate, tempAnalysis, emerging, learnings)
	report.StrategicRadar = stratRadar

	// Extract Backlog from weekly summary (canonical English or legacy Portuguese)
	sumarioFile := filepath.Join(e.vaultRoot, filepath.FromSlash(config.WeeklySummaryPath(e.vaultRoot, time.Now().Year())))
	if data, err := os.ReadFile(sumarioFile); err == nil { //nolint:gosec // intentional
		lines := strings.Split(string(data), "\n")
		currentPriority := ""

		for _, l := range lines {
			trimmed := strings.TrimSpace(l)
			if strings.HasPrefix(trimmed, "###") || strings.HasPrefix(trimmed, "## ") {
				if strings.Contains(trimmed, "P0") || strings.Contains(trimmed, "🔴") {
					currentPriority = "P0"
				} else if strings.Contains(trimmed, "P1") || strings.Contains(trimmed, "🟡") {
					currentPriority = "P1"
				} else {
					currentPriority = ""
				}
				continue
			}

			if strings.HasPrefix(trimmed, "- [ ]") {
				switch currentPriority {
				case "P0":
					report.BacklogP0 = append(report.BacklogP0, trimmed)
				case "P1":
					report.BacklogP1 = append(report.BacklogP1, trimmed)
				}
			}
		}
	}

	// Generate Handoff Questions
	for _, ec := range emerging {
		report.HandoffQuestions = append(report.HandoffQuestions, HandoffQuestion{
			Topic:    ec.Title,
			Type:     "emerging_concept",
			Question: fmt.Sprintf("Would you like to scaffold a technical note in notes/ for '%s'?", ec.Title),
			Context:  ec.Context,
		})
	}
	for _, it := range inboxTriaged {
		if it.Confidence != "HIGH" {
			report.HandoffQuestions = append(report.HandoffQuestions, HandoffQuestion{
				Topic:    it.File,
				Type:     "inbox_triage",
				Question: fmt.Sprintf("Promote draft '%s' to '%s' or keep in inbox?", it.File, it.SuggestedCategory),
				Context:  it.Snippet,
			})
		}
	}

	backlogLines := append(append([]string(nil), report.BacklogP0...), report.BacklogP1...)
	for _, ticketID := range extractJiraTickets(e.vaultRoot, backlogLines) {
		contextLine := ""
		for _, bl := range backlogLines {
			if strings.Contains(bl, ticketID) {
				contextLine = bl
				break
			}
		}
		report.HandoffQuestions = append(report.HandoffQuestions, HandoffQuestion{
			Topic:    ticketID,
			Type:     "jira_sync",
			Question: fmt.Sprintf("Ticket %s was found in your active backlog. Is it already closed in Jira? Should we mark it as done?", ticketID),
			Context:  contextLine,
		})
	}
	p3Duration := time.Since(startPhase3)

	// 4. Layer 4: Metacognition & Self-Evaluation
	startPhase4 := time.Now()
	timings := make([]StageTiming, 0, 5)
	timings = append(timings,
		StageTiming{
			Name:        "Phase 1: Deterministic Graph Hygiene",
			DurationMs:  p1Duration.Milliseconds(),
			ItemsCount:  report.TotalFilesScanned,
			Description: fmt.Sprintf("%d files scanned, %d fixed links", report.TotalFilesScanned, report.FixedLinksCount),
		},
		StageTiming{
			Name:        "Phase 2: Strategic Telemetry & Radar",
			DurationMs:  p2Duration.Milliseconds(),
			ItemsCount:  len(report.SyncedPeople),
			Description: fmt.Sprintf("%d people synced, radar compiled", len(report.SyncedPeople)),
		},
		StageTiming{
			Name:        "Phase 3: Zettelkasten Inbox Triage",
			DurationMs:  p3Duration.Milliseconds(),
			ItemsCount:  len(report.InboxTriaged),
			Description: fmt.Sprintf("%d drafts triaged, %d emerging concepts", len(report.InboxTriaged), len(report.EmergingConcepts)),
		},
	)
	metaRep := RunMetacognitivePass(e.vaultRoot, report, timings)
	p4Duration := time.Since(startPhase4)

	// 5. Layer 5: Active Zettelkasten Knowledge Synthesis
	startPhase5 := time.Now()
	var syntheses []SynthesisDraft
	if e.synthesize {
		syntheses, err = InduceKnowledgeSyntheses(e.vaultRoot, report, autoFix, dryRun)
		if err != nil {
			return report, err
		}
	}
	metaRep.Syntheses = syntheses
	p5Duration := time.Since(startPhase5)

	timings = append(timings, StageTiming{
		Name:        "Phase 4: Metacognition & Self-Evaluation",
		DurationMs:  p4Duration.Milliseconds(),
		ItemsCount:  len(metaRep.Insights),
		Description: fmt.Sprintf("%d insights, %d bottlenecks flagged", len(metaRep.Insights), len(metaRep.Bottlenecks)),
	})
	timings = append(timings, StageTiming{
		Name:        "Phase 5: Knowledge Synthesis Induction",
		DurationMs:  p5Duration.Milliseconds(),
		ItemsCount:  len(syntheses),
		Description: fmt.Sprintf("%d cross-domain synthesis notes induced", len(syntheses)),
	})
	metaRep.Timings = timings
	metaRep.TotalDurationMs = p1Duration.Milliseconds() + p2Duration.Milliseconds() + p3Duration.Milliseconds() + p4Duration.Milliseconds() + p5Duration.Milliseconds()
	report.Metacognition = metaRep

	// Persist derived artifacts only for an executing cycle.
	if !dryRun {
		handoffData, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			return report, err
		}
		handoffPath := filepath.Join(e.vaultRoot, ".daneel", "cache", "dream_handoff.json")
		if err := safefile.WriteFile(e.vaultRoot, handoffPath, handoffData, 0600); err != nil {
			return report, fmt.Errorf("save dream handoff: %w", err)
		}
		if err := AppendHandoffEvent(e.vaultRoot, BuildDreamHandoffEvent(targetDate, report)); err != nil {
			return report, fmt.Errorf("append handoff ledger: %w", err)
		}
		if err := AppendEvolutionLog(e.vaultRoot, targetDate, report); err != nil {
			return report, err
		}
		if err := UpdateMetricsDashboard(e.vaultRoot, report, len(notes)); err != nil {
			return report, err
		}
	}

	return report, nil
}

func shortArchetypeCode(archID string) string {
	return config.ShortArchetypeCode(strings.TrimSpace(archID))
}

func lookupArchetypeMetric(m map[string]float64, archID string) float64 {
	return config.LookupArchetypeMetric(m, archID)
}

var nonJiraTicketPrefixes = map[string]bool{
	"ADR": true, "RFC": true, "DD": true, "NR": true, "ISO": true, "IEC": true,
	"CWE": true, "CVE": true, "CVSS": true, "POSTM": true, "PR": true, "MR": true,
	"OKR": true, "KPI": true, "SLA": true, "SLO": true, "SLI": true, "PRD": true,
	"TDD": true, "BDD": true, "API": true, "HTTP": true, "HTTPS": true, "UTF": true,
	"SHA": true, "TLS": true, "SSL": true, "JWT": true, "OIDC": true, "SAML": true,
	"SQL": true, "CSV": true, "JSON": true, "YAML": true, "HTML": true, "CSS": true,
	"DOM": true, "UUID": true, "GUID": true, "NIST": true, "SOC": true, "PCI": true,
	"LGPD": true, "GDPR": true, "HIPAA": true, "OWASP": true, "FIG": true, "SEC": true,
	"CAP": true, "DOC": true, "NOTE": true, "MOD": true, "VER": true, "REL": true,
	"REV": true, "WEEK": true, "SEM": true, "MES": true, "ANO": true, "DIA": true,
	"Q1": true, "Q2": true, "Q3": true, "Q4": true,
	"P0": true, "P1": true, "P2": true, "P3": true,
	"S0": true, "S1": true, "S2": true,
}

var (
	reMDLinkTarget  = regexp.MustCompile(`\]\([^)]*\)`)
	reRawURL        = regexp.MustCompile(`https?://\S+`)
	reJiraCandidate = regexp.MustCompile(`\b([A-Z][A-Z0-9]{1,9})-([0-9]+)\b`)
	reJiraFileKey   = regexp.MustCompile(`^([A-Z][A-Z0-9]{1,9})-[0-9]+\.md$`)
	reJQLProjectEq  = regexp.MustCompile(`(?i)\bproject\s*=\s*["']?([A-Z][A-Z0-9]{1,9})["']?`)
	reJQLProjectIn  = regexp.MustCompile(`(?i)\bproject\s+in\s*\(([^)]+)\)`)
	reJiraKeyOnly   = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,9}$`)
)

func discoverJiraProjectKeys(vaultRoot string) map[string]bool {
	keys := make(map[string]bool)
	if vaultRoot == "" {
		return keys
	}

	if cfg, err := config.LoadConfig(vaultRoot, "", false); err == nil && cfg != nil && cfg.Harvester.Jira != nil {
		for _, q := range cfg.Harvester.Jira.Queries {
			for _, m := range reJQLProjectEq.FindAllStringSubmatch(q.JQL, -1) {
				if len(m) > 1 {
					keys[strings.ToUpper(m[1])] = true
				}
			}
			for _, m := range reJQLProjectIn.FindAllStringSubmatch(q.JQL, -1) {
				if len(m) > 1 {
					for _, part := range strings.Split(m[1], ",") {
						clean := strings.ToUpper(strings.Trim(strings.TrimSpace(part), `"'`))
						if reJiraKeyOnly.MatchString(clean) {
							keys[clean] = true
						}
					}
				}
			}
		}
	}

	jiraDir := filepath.Join(vaultRoot, filepath.FromSlash(config.SourcesDir(vaultRoot)), "jira")
	if entries, err := os.ReadDir(jiraDir); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			if m := reJiraFileKey.FindStringSubmatch(e.Name()); len(m) > 1 {
				keys[m[1]] = true
			}
		}
	}

	return keys
}

func extractJiraTickets(vaultRoot string, lines []string) []string {
	knownProjects := discoverJiraProjectKeys(vaultRoot)
	seen := make(map[string]bool)
	var tickets []string

	for _, line := range lines {
		sanitized := reMDLinkTarget.ReplaceAllString(line, "]")
		sanitized = reRawURL.ReplaceAllString(sanitized, " ")
		matches := reJiraCandidate.FindAllStringSubmatch(sanitized, -1)
		for _, m := range matches {
			if len(m) < 3 {
				continue
			}
			prefix := m[1]
			if nonJiraTicketPrefixes[prefix] {
				continue
			}
			if len(knownProjects) > 0 && !knownProjects[prefix] {
				continue
			}
			ticketID := prefix + "-" + m[2]
			if !seen[ticketID] {
				seen[ticketID] = true
				tickets = append(tickets, ticketID)
			}
		}
	}

	return tickets
}

func roundFloat(val float64, precision uint) float64 {
	ratio := 1.0
	for i := uint(0); i < precision; i++ {
		ratio *= 10.0
	}
	return float64(int(val*ratio+0.5)) / ratio
}

// UpdateMetricsDashboard generates a markdown dashboard and overwrites the resolved metrics dashboard file.
func UpdateMetricsDashboard(vaultRoot string, report *FullDreamReport, totalNotes int) error {
	var sb strings.Builder

	sb.WriteString("# 🦅 Second Brain Central Dashboard (Auto-Generated by Dream Cycle)\n\n")
	fmt.Fprintf(&sb, "*Last autonomous update:* %s\n\n", report.GeneratedAt)

	sb.WriteString("## 🏥 1. Zettelkasten Inventory & Health\n")
	fmt.Fprintf(&sb, "- **Total Entries (All Folders):** %d scanned notes\n", totalNotes)

	if report.WorkspaceSummary != nil {
		fmt.Fprintf(&sb, "- **Local Workspace Size:** %d repositories on disk\n", report.WorkspaceSummary.TotalRepos)
	}
	fmt.Fprintf(&sb, "- **Link Cleanup & Healing:** %d links fixed in the last cycle\n", report.FixedLinksCount)
	if report.BrokenLinksCount > 0 {
		fmt.Fprintf(&sb, "- **⚠️ Debt Alert:** %d broken links found\n", report.BrokenLinksCount)
	}
	sb.WriteString("\n")

	sb.WriteString("## 📊 2. Staff Engineering Allocation (7-Day Rolling Window)\n")
	if report.TemporalAnalysis != nil {
		cfg, _ := config.LoadConfig(vaultRoot, "", false)
		archetypes := config.DefaultTaxonomyArchetypes()
		if cfg != nil {
			archetypes = cfg.GetTaxonomyArchetypes()
		}
		fmt.Fprintf(&sb, "- **Logged Work Volume:** %.1fh across %d active days\n", report.TemporalAnalysis.TotalHours, report.TemporalAnalysis.DaysWithLogs)
		for _, arch := range archetypes {
			code := shortArchetypeCode(arch.ID)
			pct := lookupArchetypeMetric(report.TemporalAnalysis.Percentages, arch.ID)
			target := ""
			if arch.TargetMin > 0 {
				target = fmt.Sprintf(" (Target: >= %.0f%%)", arch.TargetMin)
			} else if arch.TargetMax > 0 {
				target = fmt.Sprintf(" (Target: <= %.0f%%)", arch.TargetMax)
			}
			fmt.Fprintf(&sb, "- **[%s] %s:** %.1f%%%s\n", code, arch.Name, pct, target)
		}
	} else {
		sb.WriteString("- *Telemetry data unavailable for the 7-day window.*\n")
	}
	sb.WriteString("\n")

	// 3. Preserve Section 3 (Agent Telemetry & Evals) if present in existing dashboard (English or legacy Portuguese)
	dashPath := filepath.Join(vaultRoot, filepath.FromSlash(config.MetricsDashboardPath(vaultRoot)))
	if data, err := os.ReadFile(dashPath); err == nil { //nolint:gosec // intentional
		evalRegex := regexp.MustCompile(`(?s)(## 🤖 3\. (?:Agent Telemetry & Evals|Telemetria de Agentes & Evals).*?(?:\n## |\z))`)
		if m := evalRegex.FindStringSubmatch(string(data)); len(m) > 1 {
			sb.WriteString(m[1])
			if !strings.HasSuffix(m[1], "\n") {
				sb.WriteString("\n")
			}
			if !strings.HasSuffix(m[1], "\n\n") {
				sb.WriteString("\n")
			}
		}
	}

	// 4. Section 4: Metacognition & Autonomous Agent Evolution
	if report.Metacognition != nil {
		sb.WriteString("## 🧠 4. Metacognition & Autonomous Agent Evolution\n")
		fmt.Fprintf(&sb, "- **Total Cycle Time:** %dms\n", report.Metacognition.TotalDurationMs)
		fmt.Fprintf(&sb, "- **Detected Bottlenecks:** %d\n", len(report.Metacognition.Bottlenecks))
		fmt.Fprintf(&sb, "- **Generated Knowledge Syntheses:** %d\n", len(report.Metacognition.Syntheses))
		fmt.Fprintf(&sb, "- **Evolution Log:** [[%s]]\n\n", config.EvolutionLogPath(vaultRoot))
	}

	// 5. Section 5: Operational Telemetry, AI FinOps & Vault Usage
	sb.WriteString("## 💰 5. Operational Telemetry, AI FinOps & Vault Usage\n")
	store, storeErr := routine.OpenDefaultStore(vaultRoot)
	if storeErr == nil && store != nil {
		defer func() { _ = store.Close() }()
		ctx := context.Background()
		parserOpts := telemetry.ParserOptions{
			Since: 7 * 24 * time.Hour,
		}
		if vaultRoot != "" {
			brainDir := filepath.Join(vaultRoot, "brain")
			if fi, err := os.Stat(brainDir); err == nil && fi.IsDir() {
				parserOpts.BrainDir = brainDir
			}
		}
		summaries, _ := telemetry.SyncSessionsToStore(ctx, store, parserOpts)

		since7d := time.Now().Add(-7 * 24 * time.Hour).Unix()
		sessions, _ := store.GetRecentSessionsTelemetry(ctx, since7d, 200)

		var totalSessions, totalSubagents int
		var totalIn, totalCache, totalOut int64
		var totalCostUSD float64

		for _, s := range sessions {
			totalSessions++
			totalSubagents += s.SubagentsCount
			totalIn += s.InputTokens
			totalCache += s.CacheReadTokens
			totalOut += s.OutputTokens
			totalCostUSD += s.EstimatedCostUSD
		}
		if len(sessions) == 0 && len(summaries) > 0 {
			for _, sum := range summaries {
				totalSessions++
				totalSubagents += sum.Record.SubagentsCount
				totalIn += sum.Record.InputTokens
				totalCache += sum.Record.CacheReadTokens
				totalOut += sum.Record.OutputTokens
				totalCostUSD += sum.Record.EstimatedCostUSD
			}
		}

		cacheRate := 0.0
		if totalIn+totalCache > 0 {
			cacheRate = float64(totalCache) / float64(totalIn+totalCache) * 100.0
		}

		dreamCost := 0.0
		if report.Metacognition != nil {
			dreamCost = report.Metacognition.EstimatedCostUSD
		}

		fmt.Fprintf(&sb, "- **AI Sessions & Subagents (7d):** %d sessions, %d subagents spawned\n", totalSessions, totalSubagents)
		fmt.Fprintf(&sb, "- **Token Usage (7d):** %d in / %d cache read / %d out (Cache Rate: %.1f%%)\n", totalIn, totalCache, totalOut, cacheRate)
		fmt.Fprintf(&sb, "- **Estimated AI Cost (7d):** $%.4f USD (Last Dream Cycle: $%.4f USD)\n", totalCostUSD, dreamCost)

		// Top Heaviest Routines
		if weights, err := store.GetRoutineWeightAggregates(ctx, since7d); err == nil && len(weights) > 0 {
			sb.WriteString("- **Heaviest Routines (7d):**\n")
			for i, w := range weights {
				if i >= 3 {
					break
				}
				fmt.Fprintf(&sb, "  - **%s:** %.0fms avg (%d runs, %d items, $%.4f USD)\n",
					w.RoutineName, w.AvgDurationMs, w.TotalRuns, w.TotalItems, w.TotalCostUSD)
			}
		}

		// Top Vault Primitives
		if cmds, err := store.GetCommandAggregates(ctx, since7d, 5); err == nil && len(cmds) > 0 {
			sb.WriteString("- **Most Used Vault Primitives (CLI / MCP):**\n")
			for i, c := range cmds {
				if i >= 3 {
					break
				}
				fmt.Fprintf(&sb, "  - `[%s] %s`: %d calls (avg latency: %.1fms)\n",
					strings.ToUpper(c.Surface), c.Command, c.TotalCalls, c.AvgDurationMs)
			}
		}
	} else {
		sb.WriteString("- *Operational telemetry unavailable.*\n")
	}
	sb.WriteString("\n")

	newContent := sb.String()
	if existing, err := os.ReadFile(dashPath); err == nil { //nolint:gosec // intentional
		if normalizeDashboardVolatileLines(string(existing)) == normalizeDashboardVolatileLines(newContent) {
			return nil
		}
	}

	return safefile.WriteFile(vaultRoot, dashPath, []byte(newContent), 0600)
}

var (
	reDashLastUpdate = regexp.MustCompile(`(?m)^\*Last autonomous update:\*.*$`)
	reDashCycleTime  = regexp.MustCompile(`(?m)^- \*\*Total Cycle Time:\*\*.*$`)
)

func normalizeDashboardVolatileLines(content string) string {
	out := reDashLastUpdate.ReplaceAllString(content, "*Last autonomous update:* <TS>")
	out = reDashCycleTime.ReplaceAllString(out, "- **Total Cycle Time:** <MS>")
	return out
}
