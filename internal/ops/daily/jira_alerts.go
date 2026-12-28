package daily

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/rjfonseca/daneel/internal/config"
)

// JiraTicketAlert represents a deterministic hygiene alert for a Flagged or stale In Review Jira ticket.
type JiraTicketAlert struct {
	Key               string   `json:"key"`
	Summary           string   `json:"summary,omitempty"`
	Status            string   `json:"status"`
	Flagged           bool     `json:"flagged,omitempty"`
	BusinessDaysStale int      `json:"business_days_stale,omitempty"`
	StatusChanged     string   `json:"status_changed,omitempty"`
	JiraURL           string   `json:"jira_url,omitempty"`
	MRURLs            []string `json:"mr_urls,omitempty"`
	Message           string   `json:"message"`
}

var (
	reMOCLink   = regexp.MustCompile(`-\s*\[([A-Z][A-Z0-9]+-[0-9]+)\]\(([^)]+)\)`)
	reJiraLink  = regexp.MustCompile(`\[Visualizar no Jira\]\((https?://[^)]+)\)`)
	reTicketH1  = regexp.MustCompile(`(?m)^#\s*(?:\[[A-Z][A-Z0-9]+-[0-9]+\]\s*)?(.+)$`)
	reFrontMat  = regexp.MustCompile(`(?s)^---\s*\r?\n(.*?)\r?\n---`)
	reValidDate = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}`)
)

// BusinessDaysBetween counts weekday (Mon-Fri) transitions strictly after from up to and including to.
func BusinessDaysBetween(from, to time.Time) int {
	start := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, time.UTC)
	end := time.Date(to.Year(), to.Month(), to.Day(), 0, 0, 0, 0, time.UTC)
	if !end.After(start) {
		return 0
	}
	days := 0
	for d := start.AddDate(0, 0, 1); !d.After(end); d = d.AddDate(0, 0, 1) {
		wd := d.Weekday()
		if wd != time.Saturday && wd != time.Sunday {
			days++
		}
	}
	return days
}

// ScanActiveJiraAlerts deterministically inspects tickets listed under "## 🚀 My Active Tickets"
// (or legacy "## 🚀 Meus Tickets Ativos") in the active tickets MOC and emits alerts for Flagged
// tickets (highest priority) and tickets stuck in "In Review" beyond the configured business-day threshold (default: 2).
func ScanActiveJiraAlerts(vaultRoot string, cfg *config.Config, now time.Time) []JiraTicketAlert {
	if vaultRoot == "" {
		return nil
	}
	if now.IsZero() {
		now = time.Now()
	}
	threshold := 2
	jiraDomain := ""
	if cfg != nil {
		threshold = cfg.GetInReviewMaxBusinessDays()
		if cfg.Harvester.Jira != nil {
			jiraDomain = strings.TrimSpace(cfg.Harvester.Jira.Domain)
		}
	}

	mocPath := filepath.Join(vaultRoot, filepath.FromSlash(config.ActiveTicketsMOCPath(vaultRoot)))
	mocBytes, err := os.ReadFile(mocPath) //nolint:gosec // intentional vault path
	if err != nil {
		return nil
	}

	mocDir := filepath.Dir(mocPath)
	absVault, _ := filepath.Abs(vaultRoot)

	lines := strings.Split(string(mocBytes), "\n")
	inActiveSection := false
	seenKeys := make(map[string]bool)
	var alerts []JiraTicketAlert

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "## ") {
			lower := strings.ToLower(trimmed)
			inActiveSection = strings.Contains(lower, "my active tickets") || strings.Contains(lower, "meus tickets ativos")
			continue
		}
		if !inActiveSection {
			continue
		}
		m := reMOCLink.FindStringSubmatch(trimmed)
		if len(m) < 3 {
			continue
		}
		key := m[1]
		if seenKeys[key] {
			continue
		}
		seenKeys[key] = true

		relTarget := strings.TrimSpace(m[2])
		absTarget, err := filepath.Abs(filepath.Join(mocDir, filepath.FromSlash(relTarget)))
		if err != nil {
			continue
		}
		if absVault != "" {
			if relCheck, err := filepath.Rel(absVault, absTarget); err != nil || strings.HasPrefix(relCheck, "..") {
				continue
			}
		}

		ticketBytes, err := os.ReadFile(absTarget) //nolint:gosec // validated inside vaultRoot
		if err != nil {
			continue
		}
		if alert, ok := evaluateTicketAlert(key, string(ticketBytes), jiraDomain, threshold, now); ok {
			alerts = append(alerts, alert)
		}
	}

	sort.Slice(alerts, func(i, j int) bool {
		if alerts[i].Flagged != alerts[j].Flagged {
			return alerts[i].Flagged
		}
		if alerts[i].BusinessDaysStale != alerts[j].BusinessDaysStale {
			return alerts[i].BusinessDaysStale > alerts[j].BusinessDaysStale
		}
		return alerts[i].Key < alerts[j].Key
	})

	return alerts
}

func evaluateTicketAlert(key, content, jiraDomain string, threshold int, now time.Time) (JiraTicketAlert, bool) {
	var rawFM map[string]interface{}
	if m := reFrontMat.FindStringSubmatch(content); len(m) > 1 {
		_ = yaml.Unmarshal([]byte(m[1]), &rawFM)
	}

	status := strings.TrimSpace(yamlString(rawFM["status"]))
	flagged := yamlBool(rawFM["flagged"])
	statusChanged := yamlDateString(rawFM["status_changed"])
	updated := yamlDateString(rawFM["updated"])
	mrURLs := yamlStringSlice(rawFM["mr_urls"])

	isInReview := strings.EqualFold(status, "In Review")
	businessDays := 0
	refDate := statusChanged
	if refDate == "" {
		refDate = updated
	}
	if isInReview && refDate != "" {
		if parsed, err := time.Parse("2006-01-02", refDate); err == nil {
			businessDays = BusinessDaysBetween(parsed, now)
		}
	}

	isStaleReview := isInReview && businessDays > threshold
	if !flagged && !isStaleReview {
		return JiraTicketAlert{}, false
	}

	jiraURL := ""
	if lm := reJiraLink.FindStringSubmatch(content); len(lm) > 1 {
		jiraURL = lm[1]
	} else if jiraDomain != "" {
		jiraURL = fmt.Sprintf("https://%s/browse/%s", jiraDomain, key)
	}

	summary := ""
	if hm := reTicketH1.FindStringSubmatch(content); len(hm) > 1 {
		summary = strings.TrimSpace(hm[1])
	}

	var parts []string
	switch {
	case flagged && isStaleReview:
		parts = append(parts, fmt.Sprintf("🚩 [FLAGGED] %s (%s, %d business days in review)", key, status, businessDays))
	case flagged:
		parts = append(parts, fmt.Sprintf("🚩 [FLAGGED] %s (%s)", key, status))
	default:
		parts = append(parts, fmt.Sprintf("⏳ [IN REVIEW] %s (%d business days since %s)", key, businessDays, refDate))
	}
	if jiraURL != "" {
		parts = append(parts, jiraURL)
	}
	if len(mrURLs) > 0 {
		parts = append(parts, fmt.Sprintf("MRs: %s", strings.Join(mrURLs, ", ")))
	}

	return JiraTicketAlert{
		Key:               key,
		Summary:           summary,
		Status:            status,
		Flagged:           flagged,
		BusinessDaysStale: businessDays,
		StatusChanged:     statusChanged,
		JiraURL:           jiraURL,
		MRURLs:            mrURLs,
		Message:           strings.Join(parts, " — "),
	}, true
}

func yamlString(v interface{}) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func yamlBool(v interface{}) bool {
	if b, ok := v.(bool); ok {
		return b
	}
	if s, ok := v.(string); ok {
		return strings.EqualFold(strings.TrimSpace(s), "true")
	}
	return false
}

func yamlDateString(v interface{}) string {
	switch val := v.(type) {
	case time.Time:
		return val.Format("2006-01-02")
	case string:
		trimmed := strings.TrimSpace(val)
		if reValidDate.MatchString(trimmed) {
			return trimmed[:10]
		}
	}
	return ""
}

func yamlStringSlice(v interface{}) []string {
	var out []string
	switch val := v.(type) {
	case []interface{}:
		for _, item := range val {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
	case []string:
		for _, s := range val {
			if strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
	}
	return out
}
