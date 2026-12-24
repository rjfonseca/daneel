//nolint:revive // package comment not required
package meetings

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"

	"github.com/rjfonseca/daneel/internal/config"
	"github.com/rjfonseca/daneel/internal/safefile"
)

// MeetingNote represents a structured meeting artifact.
type MeetingNote struct {
	SourceFile   string   `json:"source_file"`
	Title        string   `json:"title"`
	Date         string   `json:"date"`
	Slug         string   `json:"slug"`
	Participants []string `json:"participants"`
	Summary      string   `json:"summary"`
	ActionItems  []string `json:"action_items"`
	Decisions    []string `json:"decisions"`
	Category     string   `json:"category"`
	SavedPath    string   `json:"saved_path"`
}

// IngestReport holds summary of batch processed meetings.
type IngestReport struct {
	TotalProcessed int           `json:"total_processed"`
	Meetings       []MeetingNote `json:"meetings"`
	UpdatedPeople  []string      `json:"updated_people"`
	CleanedInbox   int           `json:"cleaned_inbox"`
}

// Processor coordinates parsing, people indexing, and OKF archiving of meeting notes.
type Processor struct {
	vaultRoot         string
	inboxDir          string
	sourcesDir        string
	sourcesRel        string
	peopleDir         string
	peopleRel         string
	dailyDir          string
	peopleLookup      map[string]string // normalized variant -> slug
	peopleEmailLookup map[string]string // lowercased email -> slug
	peopleNames       map[string]string // slug -> full name
}

// NewProcessor creates a new meeting processor instance.
func NewProcessor(vaultRoot string) *Processor {
	peopleRel := config.PeopleDir(vaultRoot)
	sourcesRel := config.MeetingsDir(vaultRoot)

	p := &Processor{
		vaultRoot:         vaultRoot,
		inboxDir:          filepath.Join(vaultRoot, filepath.FromSlash(config.InboxDir(vaultRoot))),
		sourcesDir:        filepath.Join(vaultRoot, filepath.FromSlash(sourcesRel)),
		sourcesRel:        sourcesRel,
		peopleDir:         filepath.Join(vaultRoot, filepath.FromSlash(peopleRel)),
		peopleRel:         peopleRel,
		dailyDir:          filepath.Join(vaultRoot, filepath.FromSlash(config.DailyDir(vaultRoot))),
		peopleLookup:      make(map[string]string),
		peopleEmailLookup: make(map[string]string),
		peopleNames:       make(map[string]string),
	}
	p.loadPeople()
	return p
}

func (p *Processor) loadPeople() {
	if _, err := os.Stat(p.peopleDir); os.IsNotExist(err) {
		return
	}

	entries, err := os.ReadDir(p.peopleDir)
	if err != nil {
		return
	}

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") || config.IsPeopleMOC(entry.Name()) {
			continue
		}

		slug := strings.TrimSuffix(entry.Name(), ".md")
		data, err := os.ReadFile(filepath.Join(p.peopleDir, entry.Name()))
		if err != nil {
			continue
		}
		content := string(data)

		fullName := strings.Title(strings.ReplaceAll(slug, "-", " ")) //nolint:staticcheck
		if m := regexp.MustCompile(`(?m)^#\s*👤?\s*(.*?)$`).FindStringSubmatch(content); len(m) > 1 {
			fullName = strings.TrimSpace(m[1])
		}

		p.peopleNames[slug] = fullName
		p.addLookup(fullName, slug)
		p.addLookup(slug, slug)
		p.addLookup(strings.ReplaceAll(slug, "-", " "), slug)

		// Parse aliases from frontmatter
		if m := regexp.MustCompile(`aliases:\s*\n((?:\s*-\s*.*?\n)+)`).FindStringSubmatch(content); len(m) > 1 {
			lines := strings.Split(m[1], "\n")
			for _, l := range lines {
				al := strings.Trim(l, "- \t\"'")
				if al != "" {
					p.addLookup(al, slug)
				}
			}
		}

		// Parse email from frontmatter
		if m := regexp.MustCompile(`(?m)^email:\s*["']?([^\s"']+@[^\s"']+)["']?\s*$`).FindStringSubmatch(content); len(m) > 1 {
			em := strings.ToLower(strings.TrimSpace(m[1]))
			if em != "" && p.peopleEmailLookup[em] == "" {
				p.peopleEmailLookup[em] = slug
			}
		}
	}
}

func (p *Processor) addLookup(variant string, slug string) {
	norm := normalizeString(variant)
	if norm != "" && p.peopleLookup[norm] == "" {
		p.peopleLookup[norm] = slug
	}
}

func (p *Processor) findPerson(rawName string) (string, string) {
	norm := normalizeString(rawName)
	if slug, ok := p.peopleLookup[norm]; ok {
		return slug, p.peopleNames[slug]
	}

	// Try first and last name match
	parts := strings.Fields(norm)
	if len(parts) >= 2 {
		short := parts[0] + " " + parts[len(parts)-1]
		if slug, ok := p.peopleLookup[short]; ok {
			return slug, p.peopleNames[slug]
		}
	}

	return "", ""
}

// ProcessInbox processes all meeting note candidates in inbox/.
func (p *Processor) ProcessInbox(deleteOriginal bool) (*IngestReport, error) {
	report := &IngestReport{
		Meetings:      []MeetingNote{},
		UpdatedPeople: []string{},
	}

	if _, err := os.Stat(p.inboxDir); os.IsNotExist(err) {
		return report, nil
	}

	entries, err := os.ReadDir(p.inboxDir)
	if err != nil {
		return nil, err
	}

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}

		nameLower := strings.ToLower(entry.Name())
		if strings.Contains(nameLower, "gemini") || strings.Contains(nameLower, "meeting") ||
			strings.Contains(nameLower, "transcript") || strings.Contains(nameLower, "notes") ||
			strings.Contains(nameLower, "sync") || strings.Contains(nameLower, "reunião") ||
			strings.Contains(nameLower, "reuniao") || strings.Contains(nameLower, "transcrição") ||
			strings.Contains(nameLower, "1:1") || strings.Contains(nameLower, "1-1") ||
			strings.Contains(nameLower, "alinhamento") || strings.Contains(nameLower, "anotações") {

			filePath := filepath.Join(p.inboxDir, entry.Name())
			note, err := p.ProcessFile(filePath)
			if err == nil && note != nil {
				report.Meetings = append(report.Meetings, *note)
				report.TotalProcessed++

				if deleteOriginal {
					_ = os.Remove(filePath)
					report.CleanedInbox++
				}
			}
		}
	}

	return report, nil
}

// ProcessZip processes meeting notes archived in a .zip file.
func (p *Processor) ProcessZip(zipPath string) (*IngestReport, error) {
	report := &IngestReport{
		Meetings:      []MeetingNote{},
		UpdatedPeople: []string{},
	}

	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, err
	}
	defer r.Close() //nolint:errcheck,gosec

	for _, f := range r.File {
		if f.FileInfo().IsDir() || !strings.HasSuffix(f.Name, ".md") {
			continue
		}

		rc, err := f.Open()
		if err != nil {
			continue
		}
		data, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			continue
		}

		note, err := p.parseAndArchive(filepath.Base(f.Name), string(data))
		if err == nil && note != nil {
			report.Meetings = append(report.Meetings, *note)
			report.TotalProcessed++
		}
	}

	return report, nil
}

// ProcessFile processes a single meeting file.
func (p *Processor) ProcessFile(filePath string) (*MeetingNote, error) {
	data, err := os.ReadFile(filePath) //nolint:gosec // intentional
	if err != nil {
		return nil, err
	}
	return p.parseAndArchive(filepath.Base(filePath), string(data))
}

var (
	reAttendeeToken   = regexp.MustCompile(`\[([^\]]+)\]\(mailto:([^)]+)\)|([A-ZÁÉÍÓÚÂÊÎÔÛÃÕÇ][a-záéíóúâêîôûãõç]+(?:\s+[A-ZÁÉÍÓÚÂÊÎÔÛÃÕÇ][a-záéíóúâêîôûãõç]+)+)`)
	reAttendeePrefix  = regexp.MustCompile(`(?i)^(?:convidados?|participantes?|participants?|attendees?)\s*:?\s*`) //nolint:misspell // Portuguese header
	reActionCheckPref = regexp.MustCompile(`^(?:\[[ xX]\]\s*)`)
	reBotWord         = regexp.MustCompile(`\bbot\b`)
	reAlphaWord       = regexp.MustCompile(`^[A-Za-zÀ-ÖØ-öø-ÿ'-]+$`)
)

func isGeminiFooterLine(line string) bool {
	lower := strings.ToLower(strings.TrimSpace(line))
	if lower == "" {
		return false
	}
	markers := []string{
		"você deve conferir as informações das anotações do gemini",
		"voce deve conferir as informacoes das anotacoes do gemini",
		"check gemini notes for accuracy",
		"review gemini notes",
		"o gemini pode cometer erros",
		"gemini can make mistakes",
		"envie feedback sobre as anotações",
		"dê feedback sobre as anotações",
		"de feedback sobre as anotacoes",
		"feedback about these notes",
	}
	for _, m := range markers {
		if strings.Contains(lower, m) {
			return true
		}
	}
	return false
}

func isValidPersonCandidate(rawName, email string) bool {
	name := strings.TrimSpace(rawName)
	lowerName := strings.ToLower(name)
	lowerEmail := strings.ToLower(strings.TrimSpace(email))

	if name == "" || strings.Contains(name, "@") || strings.Contains(name, "~~") {
		return false
	}
	if strings.Contains(lowerEmail, "resource.calendar.google.com") {
		return false
	}

	blockedTokens := []string{
		"gemini", "notetaker", "fathom", "fireflies", "otter", "avoma",
		"read.ai", "gong", "noreply", "no-reply",
		"squad", "equipe", "team", "grupo", "group", "tribo", "tribe",
		"guild", "chapter", "comite", "comitê", "committee",
		"all-", "eng-", "dev-", "ops-", "tech-", "everyone", "todos",
		"sala ", "sala-", "room ", "room-", "calendar", "meet ",
	}
	for _, tok := range blockedTokens {
		if strings.Contains(lowerName, tok) || (lowerEmail != "" && strings.Contains(lowerEmail, tok)) {
			return false
		}
	}
	if reBotWord.MatchString(lowerName) || (lowerEmail != "" && reBotWord.MatchString(lowerEmail)) {
		return false
	}

	words := strings.Fields(name)
	alphaWords := 0
	for _, w := range words {
		if reAlphaWord.MatchString(w) {
			alphaWords++
		}
	}
	return alphaWords >= 2
}

func (p *Processor) resolveAttendee(rawName, email string) (display string, link string, dedupKey string, ok bool) {
	if email != "" {
		if slug, found := p.peopleEmailLookup[strings.ToLower(strings.TrimSpace(email))]; found {
			fullName := p.peopleNames[slug]
			return fullName, fmt.Sprintf("[%s](../../%s/%s.md)", fullName, p.peopleRel, slug), "slug:" + slug, true
		}
	}
	cleanName := strings.TrimSpace(rawName)
	if cleanName != "" && !strings.Contains(cleanName, "~~") && !strings.Contains(cleanName, "@") {
		if slug, fullName := p.findPerson(cleanName); slug != "" {
			return fullName, fmt.Sprintf("[%s](../../%s/%s.md)", fullName, p.peopleRel, slug), "slug:" + slug, true
		}
	}
	if !isValidPersonCandidate(cleanName, email) {
		return "", "", "", false
	}
	return cleanName, cleanName, "name:" + normalizeString(cleanName), true
}

func (p *Processor) parseAndArchive(filename string, rawContent string) (*MeetingNote, error) {
	// Extract Date
	dateStr := time.Now().Format("2006-01-02")
	dateRegex := regexp.MustCompile(`(\d{4})[-_](\d{2})[-_](\d{2})`)
	if m := dateRegex.FindStringSubmatch(filename); len(m) > 3 {
		dateStr = fmt.Sprintf("%s-%s-%s", m[1], m[2], m[3])
	} else if m := dateRegex.FindStringSubmatch(rawContent); len(m) > 3 {
		dateStr = fmt.Sprintf("%s-%s-%s", m[1], m[2], m[3])
	}

	// Clean Title
	title := strings.TrimSuffix(filename, ".md")
	title = regexp.MustCompile(`\s*-\s*\d{4}[-_]\d{2}[-_]\d{2}.*$`).ReplaceAllString(title, "")
	title = regexp.MustCompile(`\s*-\s*(?:Anotações do Gemini|Notes by Gemini).*$`).ReplaceAllString(title, "")
	title = strings.TrimSpace(title)
	if title == "" {
		title = "Alignment Meeting"
	}

	slug := slugify(title)

	// Parse Attendees, Summary, and Action Items line by line
	var participants []string
	var participantLinks []string
	var summaryLines []string
	var actionItems []string

	seenParticipants := make(map[string]bool)
	seenSummary := make(map[string]bool)
	seenActions := make(map[string]bool)

	consumeAttendees := func(raw string) {
		for _, match := range reAttendeeToken.FindAllStringSubmatch(raw, -1) {
			label := strings.TrimSpace(match[1])
			email := strings.TrimSpace(match[2])
			if label == "" {
				label = strings.TrimSpace(match[3])
			}
			display, link, key, ok := p.resolveAttendee(label, email)
			if !ok || seenParticipants[key] {
				continue
			}
			seenParticipants[key] = true
			participants = append(participants, display)
			participantLinks = append(participantLinks, link)
			if strings.HasPrefix(key, "slug:") {
				p.syncPersonInteraction(strings.TrimPrefix(key, "slug:"), dateStr, title)
			}
		}
	}

	lines := strings.Split(rawContent, "\n")
	currentSection := ""

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		lower := strings.ToLower(trimmed)

		if isGeminiFooterLine(trimmed) {
			currentSection = ""
			continue
		}

		if strings.HasPrefix(lower, "convidado") || strings.HasPrefix(lower, "participan") || strings.HasPrefix(lower, "attendee") {
			currentSection = "attendees"
			if rawNames := strings.TrimSpace(reAttendeePrefix.ReplaceAllString(trimmed, "")); rawNames != "" {
				consumeAttendees(rawNames)
			}
			continue
		}

		isHeading := strings.HasPrefix(trimmed, "###") || strings.HasPrefix(trimmed, "##")
		if isHeading || strings.HasPrefix(lower, "**resumo") || strings.HasPrefix(lower, "**summary") {
			switch {
			case strings.Contains(lower, "resumo") || strings.Contains(lower, "summary"):
				currentSection = "summary"
				continue
			case strings.Contains(lower, "próximas etapas") || strings.Contains(lower, "proximas etapas") ||
				strings.Contains(lower, "encaminhamentos") || strings.Contains(lower, "ações") ||
				strings.Contains(lower, "acoes") || strings.Contains(lower, "action items") ||
				strings.Contains(lower, "suggested next steps") || strings.Contains(lower, "next steps"):
				currentSection = "actions"
				continue
			default:
				currentSection = ""
				continue
			}
		}

		if strings.HasPrefix(lower, "anexos") || strings.HasPrefix(lower, "attachments") ||
			strings.HasPrefix(lower, "registros") || strings.HasPrefix(lower, "detalhes") ||
			strings.HasPrefix(lower, "details") || strings.HasPrefix(lower, "transcrição") ||
			strings.HasPrefix(lower, "transcript") {
			currentSection = ""
			continue
		}

		switch currentSection {
		case "attendees":
			if trimmed != "" {
				consumeAttendees(trimmed)
			}
		case "summary":
			if trimmed != "" {
				normLine := normalizeString(trimmed)
				if normLine != "" && !seenSummary[normLine] {
					seenSummary[normLine] = true
					summaryLines = append(summaryLines, trimmed)
				}
			}
		case "actions":
			if (strings.HasPrefix(trimmed, "-") || strings.HasPrefix(trimmed, "*")) && len(trimmed) > 2 {
				item := strings.TrimSpace(strings.TrimLeft(trimmed, "-* \t"))
				item = strings.TrimSpace(reActionCheckPref.ReplaceAllString(item, ""))
				normItem := normalizeString(item)
				if item != "" && normItem != "" && !seenActions[normItem] {
					seenActions[normItem] = true
					actionItems = append(actionItems, item)
				}
			}
		}
	}

	summary := strings.Join(summaryLines, "\n\n")

	// Format OKF Archived Document
	var sb strings.Builder
	sb.WriteString("---\n")
	sb.WriteString("type: source\n")
	sb.WriteString("subtype: meeting\n")
	fmt.Fprintf(&sb, "description: Notes and decisions from meeting %s on %s.\n", title, dateStr)
	sb.WriteString("tags:\n")
	fmt.Fprintf(&sb, "  - %s\n", p.sourcesRel)
	if len(participantLinks) > 0 {
		sb.WriteString("participants:\n")
		for _, pl := range participantLinks {
			fmt.Fprintf(&sb, "  - \"%s\"\n", pl)
		}
	}
	sb.WriteString("---\n\n")

	fmt.Fprintf(&sb, "# 🎙️ %s\n\n", title)
	fmt.Fprintf(&sb, "**Date:** %s\n", dateStr)
	if len(participantLinks) > 0 {
		fmt.Fprintf(&sb, "**Participants:** %s\n\n", strings.Join(participantLinks, ", "))
	} else {
		sb.WriteString("\n")
	}

	sb.WriteString("---\n\n")

	if summary != "" {
		sb.WriteString("## 📌 Executive Summary\n\n")
		sb.WriteString(summary + "\n\n")
	}

	if len(actionItems) > 0 {
		sb.WriteString("## 🎯 Action Items & Next Steps\n\n")
		for _, a := range actionItems {
			fmt.Fprintf(&sb, "- [ ] %s\n", a)
		}
		sb.WriteString("\n")
	}

	destFilename := fmt.Sprintf("%s-%s.md", dateStr, slug)
	destPath := filepath.Join(p.sourcesDir, destFilename)
	_ = os.MkdirAll(p.sourcesDir, 0750)

	if err := safefile.WriteFile(p.vaultRoot, destPath, []byte(sb.String()), 0600); err != nil {
		return nil, err
	}

	return &MeetingNote{
		SourceFile:   filename,
		Title:        title,
		Date:         dateStr,
		Slug:         slug,
		Participants: participants,
		Summary:      summary,
		ActionItems:  actionItems,
		SavedPath:    filepath.ToSlash(filepath.Join(p.sourcesRel, destFilename)),
	}, nil
}

func (p *Processor) syncPersonInteraction(slug string, dateStr string, title string) {
	personFile := filepath.Join(p.peopleDir, slug+".md")
	data, err := os.ReadFile(personFile) //nolint:gosec // intentional
	if err != nil {
		return
	}

	content := string(data)
	if strings.Contains(content, fmt.Sprintf("- **%s**", dateStr)) || strings.Contains(content, fmt.Sprintf("**%s**", dateStr)) {
		return
	}

	entry := fmt.Sprintf("- **%s** - Meeting: %s.\n", dateStr, title)
	if strings.Contains(content, "## 🤝 Histórico de Interações\n") {
		content = strings.Replace(content, "## 🤝 Histórico de Interações\n", "## 🤝 Histórico de Interações\n"+entry, 1)
		_ = safefile.WriteFile(p.vaultRoot, personFile, []byte(content), 0600)
	} else if strings.Contains(content, "## 🤝 Recent Interaction History\n") {
		content = strings.Replace(content, "## 🤝 Recent Interaction History\n", "## 🤝 Recent Interaction History\n"+entry, 1)
		_ = safefile.WriteFile(p.vaultRoot, personFile, []byte(content), 0600)
	} else if strings.Contains(content, "## 🤝 Interactions\n") {
		content = strings.Replace(content, "## 🤝 Interactions\n", "## 🤝 Interactions\n"+entry, 1)
		_ = safefile.WriteFile(p.vaultRoot, personFile, []byte(content), 0600)
	}
}

func normalizeString(s string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	res, _, _ := transform.String(t, strings.ToLower(s))
	reg := regexp.MustCompile(`[^a-z0-9\s]`)
	clean := reg.ReplaceAllString(res, "")
	return strings.TrimSpace(clean)
}

func slugify(s string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	res, _, _ := transform.String(t, strings.ToLower(s))
	reg := regexp.MustCompile(`[^a-z0-9\s-]`)
	clean := reg.ReplaceAllString(res, "")
	clean = regexp.MustCompile(`[-\s]+`).ReplaceAllString(clean, "-")
	return strings.Trim(clean, "-")
}
