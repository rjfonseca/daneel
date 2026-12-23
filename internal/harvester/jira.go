//nolint:revive // package comment not required
package harvester

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/rjfonseca/daneel/internal/config"
)

const (
	jiraCacheVersionKey    = "__schema_version__"
	jiraCacheSchemaVersion = "2"
)

var (
	reGitLabMRURL = regexp.MustCompile(`https?://[^\s"'<>)]+/-/merge_requests/\d+`)
	reGitHubPRURL = regexp.MustCompile(`https?://github\.com/[^\s"'<>)/]+/[^\s"'<>)/]+/pull/\d+`)
)

type JiraHarvester struct { //nolint:revive
	vaultPath string
	token     string
	cfg       config.HarvesterConfig
	client    *HTTPClient
	baseURL   string
	nowFunc   func() time.Time
}

func NewJiraHarvester(vaultPath, token string, cfg config.HarvesterConfig) *JiraHarvester { //nolint:revive
	if token == "" {
		token = os.Getenv("DANEEL_JIRA_TOKEN")
	}
	return &JiraHarvester{
		vaultPath: vaultPath,
		token:     token,
		cfg:       cfg,
		client:    newHTTPClient(),
		nowFunc:   time.Now,
	}
}

type jiraSearchResponse struct {
	Issues []jiraIssue `json:"issues"`
}

type jiraIssue struct {
	Key            string                     `json:"key"`
	Fields         jiraIssueField             `json:"fields"`
	RawFields      map[string]json.RawMessage `json:"-"`
	RenderedFields *jiraRenderedField         `json:"renderedFields"`
}

func (i *jiraIssue) UnmarshalJSON(data []byte) error {
	var raw struct {
		Key            string             `json:"key"`
		Fields         json.RawMessage    `json:"fields"`
		RenderedFields *jiraRenderedField `json:"renderedFields"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	i.Key = raw.Key
	i.RenderedFields = raw.RenderedFields
	if len(raw.Fields) > 0 {
		if err := json.Unmarshal(raw.Fields, &i.Fields); err != nil {
			return err
		}
		_ = json.Unmarshal(raw.Fields, &i.RawFields)
	}
	return nil
}

type jiraIssueField struct {
	Summary                  string     `json:"summary"`
	Created                  string     `json:"created"`
	Updated                  string     `json:"updated"`
	StatusCategoryChangeDate string     `json:"statuscategorychangedate"`
	Status                   jiraStatus `json:"status"`
	Assignee                 *jiraUser  `json:"assignee"`
	Reporter                 *jiraUser  `json:"reporter"`
}

type jiraFieldMeta struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Schema struct {
		Custom string `json:"custom"`
	} `json:"schema"`
}

type jiraRenderedField struct {
	Description string                `json:"description"`
	Comment     jiraRenderedCommentPg `json:"comment"`
}

type jiraStatus struct {
	Name string `json:"name"`
}

type jiraUser struct {
	DisplayName string `json:"displayName"`
}

type jiraRenderedCommentPg struct {
	Comments []jiraRenderedComment `json:"comments"`
}

type jiraRenderedComment struct {
	Author  *jiraUser `json:"author"`
	Created string    `json:"created"`
	Body    string    `json:"body"`
}

type issueEnrichment struct {
	flagged       bool
	statusChanged string
	mrURLs        []string
}

func (h *JiraHarvester) apiBaseURL(domain string) string {
	if strings.TrimSpace(h.baseURL) != "" {
		return strings.TrimRight(h.baseURL, "/")
	}
	return fmt.Sprintf("https://%s", domain)
}

func (h *JiraHarvester) now() time.Time {
	if h.nowFunc != nil {
		return h.nowFunc()
	}
	return time.Now()
}

func (h *JiraHarvester) inReviewThreshold() int {
	if h.cfg.Jira != nil && h.cfg.Jira.InReviewMaxBusinessDays > 0 {
		return h.cfg.Jira.InReviewMaxBusinessDays
	}
	return 2
}

func (h *JiraHarvester) discoverFlaggedFieldID(ctx context.Context, baseURL, auth string) string {
	if h.cfg.Jira != nil && strings.TrimSpace(h.cfg.Jira.FlaggedFieldID) != "" {
		return strings.TrimSpace(h.cfg.Jira.FlaggedFieldID)
	}

	req, err := http.NewRequestWithContext(ctx, "GET", baseURL+"/rest/api/3/field", nil)
	if err != nil {
		return ""
	}
	req.Header.Add("Authorization", "Basic "+auth)
	req.Header.Add("Accept", "application/json")

	resp, err := h.client.doWithRetry(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close() //nolint:errcheck,gosec
	if resp.StatusCode != http.StatusOK {
		return ""
	}

	var fields []jiraFieldMeta
	if err := json.NewDecoder(resp.Body).Decode(&fields); err != nil {
		return ""
	}
	for _, f := range fields {
		customLower := strings.ToLower(f.Schema.Custom)
		if strings.EqualFold(f.Name, "Flagged") || strings.Contains(customLower, "impediment") || strings.Contains(customLower, "gh-flagged") {
			return f.ID
		}
	}
	return ""
}

func parseFlaggedField(raw json.RawMessage) bool {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" || trimmed == "[]" {
		return false
	}

	var items []struct {
		Value string `json:"value"`
	}
	if err := json.Unmarshal(raw, &items); err == nil {
		for _, it := range items {
			if strings.TrimSpace(it.Value) != "" {
				return true
			}
		}
		return false
	}

	var single struct {
		Value string `json:"value"`
	}
	if err := json.Unmarshal(raw, &single); err == nil {
		return strings.TrimSpace(single.Value) != ""
	}

	return false
}

func parseStatusChangedDate(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) < 10 {
		return ""
	}
	candidate := trimmed[:10]
	if _, err := time.Parse("2006-01-02", candidate); err != nil {
		return ""
	}
	return candidate
}

func extractMRURLs(issue jiraIssue) []string {
	if issue.RenderedFields == nil {
		return nil
	}
	seen := make(map[string]bool)
	scan := func(text string) {
		for _, u := range reGitLabMRURL.FindAllString(text, -1) {
			seen[u] = true
		}
		for _, u := range reGitHubPRURL.FindAllString(text, -1) {
			seen[u] = true
		}
	}

	scan(issue.RenderedFields.Description)
	for _, c := range issue.RenderedFields.Comment.Comments {
		scan(c.Body)
	}

	if len(seen) == 0 {
		return nil
	}
	urls := make([]string, 0, len(seen))
	for u := range seen {
		urls = append(urls, u)
	}
	sort.Strings(urls)
	return urls
}

func businessDaysBetween(from, to time.Time) int {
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

func (h *JiraHarvester) Harvest(ctx context.Context) (*HarvestStats, error) { //nolint:revive
	start := time.Now()
	stats := &HarvestStats{
		Platform: "jira",
	}

	if h.cfg.Jira == nil {
		return nil, fmt.Errorf("jira config not found in harvester config")
	}

	domain := h.cfg.Jira.Domain
	email := h.cfg.Jira.Email
	if domain == "" || email == "" || h.token == "" {
		return nil, fmt.Errorf("domain, email or DANEEL_JIRA_TOKEN missing")
	}

	baseURL := h.apiBaseURL(domain)
	auth := base64.StdEncoding.EncodeToString([]byte(fmt.Sprintf("%s:%s", email, h.token)))

	cachePath := resolveHarvestCachePath(h.vaultPath, "jira_harvest_cache.json")
	legacyCachePath := filepath.Join(config.XDGCacheDir(), "jira_harvest_cache.json")
	cache := loadCacheWithFallback(cachePath, legacyCachePath)
	if cache[jiraCacheVersionKey] != jiraCacheSchemaVersion {
		cache = map[string]string{
			jiraCacheVersionKey: jiraCacheSchemaVersion,
		}
	}
	defer func() { saveCache(cachePath, cache) }()

	// Validate authentication first
	myselfURL := baseURL + "/rest/api/3/myself"
	reqMyself, _ := http.NewRequestWithContext(ctx, "GET", myselfURL, nil)
	reqMyself.Header.Add("Authorization", "Basic "+auth)
	reqMyself.Header.Add("Accept", "application/json")
	respMyself, err := h.client.doWithRetry(reqMyself)
	if err != nil {
		return nil, fmt.Errorf("failed to check authentication: %w", err)
	}
	if respMyself.StatusCode != http.StatusOK {
		respMyself.Body.Close() //nolint:errcheck,gosec // fully read or safe to ignore
		return nil, fmt.Errorf("jira authentication failed (HTTP %d). Check your email in .daneel.yaml and your DANEEL_JIRA_TOKEN", respMyself.StatusCode)
	}
	respMyself.Body.Close() //nolint:errcheck,gosec // fully read or safe to ignore

	flaggedFieldID := h.discoverFlaggedFieldID(ctx, baseURL, auth)
	searchFields := []string{"summary", "status", "assignee", "reporter", "created", "updated", "comment", "description", "statuscategorychangedate"}
	if flaggedFieldID != "" {
		searchFields = append(searchFields, flaggedFieldID)
	}

	now := h.now()
	inReviewThreshold := h.inReviewThreshold()
	mocContent := "# 📌 MOC: Tickets Ativos\n\n"

	for _, query := range h.cfg.Jira.Queries {
		mocContent += fmt.Sprintf("## 🚀 %s\n", query.Name)

		targetDir := filepath.Join(h.vaultPath, query.TargetDir)
		os.MkdirAll(targetDir, 0750) //nolint:errcheck,gosec

		apiURL := baseURL + "/rest/api/3/search/jql"
		bodyData := map[string]interface{}{
			"jql":        query.JQL,
			"maxResults": 100,
			"fields":     searchFields,
			"expand":     "renderedFields",
		}
		bodyBytes, _ := json.Marshal(bodyData)
		req, _ := http.NewRequestWithContext(ctx, "POST", apiURL, strings.NewReader(string(bodyBytes)))

		req.Header.Add("Authorization", "Basic "+auth)
		req.Header.Add("Accept", "application/json")
		req.Header.Add("Content-Type", "application/json")

		resp, err := h.client.doWithRetry(req)
		if err != nil {
			fmt.Printf("❌ Failed to query %s: %v\n", query.Name, err)
			continue
		}

		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close() //nolint:errcheck,gosec // fully read or safe to ignore
			fmt.Printf("❌ Failed to query %s (HTTP %d): %s\n", query.Name, resp.StatusCode, string(body))
			continue
		}

		var searchRes jiraSearchResponse
		bodyBytes2, _ := io.ReadAll(resp.Body)
		if err := json.Unmarshal(bodyBytes2, &searchRes); err != nil {
			fmt.Printf("❌ JSON decode error for %s: %v\n", query.Name, err)
			fmt.Printf("Body: %s\n", string(bodyBytes2))
			resp.Body.Close() //nolint:errcheck,gosec // fully read or safe to ignore
			continue
		}

		if len(searchRes.Issues) == 0 {
			fmt.Printf("⚠️ No issues found for %s. Jira response: %s\n", query.Name, string(bodyBytes2))
		}
		resp.Body.Close() //nolint:errcheck,gosec // fully read or safe to ignore

		for _, issue := range searchRes.Issues {
			stats.TotalDocsFound++

			var flagged bool
			if flaggedFieldID != "" && issue.RawFields != nil {
				flagged = parseFlaggedField(issue.RawFields[flaggedFieldID])
			}
			enrichment := issueEnrichment{
				flagged:       flagged,
				statusChanged: parseStatusChangedDate(issue.Fields.StatusCategoryChangeDate),
				mrURLs:        extractMRURLs(issue),
			}
			fingerprint := fmt.Sprintf("%s|flagged=%t|sc=%s", issue.Fields.Updated, enrichment.flagged, enrichment.statusChanged)

			if lastFP, ok := cache[issue.Key]; ok && lastFP == fingerprint {
				stats.SkippedCount++
			} else {
				content := h.formatIssue(issue, domain, query.TargetDir, enrichment)
				destPath := filepath.Join(targetDir, issue.Key+".md")
				os.WriteFile(destPath, []byte(content), 0600) //nolint:errcheck,gosec

				cache[issue.Key] = fingerprint
				stats.DownloadedCount++
			}

			// Build visual markers for MOC
			var markers []string
			if enrichment.flagged {
				markers = append(markers, "🚩")
			}
			if strings.EqualFold(strings.TrimSpace(issue.Fields.Status.Name), "In Review") {
				refDate := enrichment.statusChanged
				if refDate == "" {
					refDate = parseStatusChangedDate(issue.Fields.Updated)
				}
				if refDate != "" {
					if t, err := time.Parse("2006-01-02", refDate); err == nil {
						if bd := businessDaysBetween(t, now); bd > inReviewThreshold {
							markers = append(markers, fmt.Sprintf("⏳ %dbd", bd))
						}
					}
				}
			}

			markerPrefix := ""
			if len(markers) > 0 {
				markerPrefix = strings.Join(markers, " ") + " "
			}
			relPath := fmt.Sprintf("../../%s/%s.md", query.TargetDir, issue.Key)
			mocContent += fmt.Sprintf("- [%s](%s) [%s] %s— %s\n", issue.Key, relPath, issue.Fields.Status.Name, markerPrefix, issue.Fields.Summary)
		}
		mocContent += "\n"
	}

	// Write MOC
	mocDir := filepath.Join(h.vaultPath, "notes", "processos") //nolint:misspell // canonical Portuguese vault category
	os.MkdirAll(mocDir, 0750)                                  //nolint:errcheck,gosec
	mocFile := filepath.Join(mocDir, "moc-tickets-ativos.md")
	os.WriteFile(mocFile, []byte(mocContent), 0600) //nolint:errcheck,gosec

	stats.DurationMs = time.Since(start).Milliseconds()
	stats.OutputDir = filepath.Join(h.vaultPath, "notes", "processos", "moc-tickets-ativos.md") //nolint:misspell // canonical Portuguese vault category

	return stats, nil
}

func (h *JiraHarvester) formatIssue(issue jiraIssue, domain, targetDir string, enrich issueEnrichment) string { //nolint:revive
	created := issue.Fields.Created
	if len(created) > 10 {
		created = created[:10]
	}
	updated := issue.Fields.Updated
	if len(updated) > 10 {
		updated = updated[:10]
	}

	assignee := "Unassigned"
	if issue.Fields.Assignee != nil {
		assignee = issue.Fields.Assignee.DisplayName
	}

	reporter := "Unknown"
	if issue.Fields.Reporter != nil {
		reporter = issue.Fields.Reporter.DisplayName
	}

	var sb strings.Builder
	sb.WriteString("---\n")
	sb.WriteString("type: source\n")
	sb.WriteString("subtipo: ticket-jira\n")
	fmt.Fprintf(&sb, "id: %s\n", issue.Key)
	fmt.Fprintf(&sb, "status: %s\n", issue.Fields.Status.Name)
	fmt.Fprintf(&sb, "flagged: %t\n", enrich.flagged)
	if enrich.statusChanged != "" {
		fmt.Fprintf(&sb, "status_changed: %s\n", enrich.statusChanged)
	} else {
		sb.WriteString("status_changed: \"\"\n")
	}
	fmt.Fprintf(&sb, "assignee: %s\n", assignee)
	fmt.Fprintf(&sb, "reporter: %s\n", reporter)
	fmt.Fprintf(&sb, "created: %s\n", created)
	fmt.Fprintf(&sb, "updated: %s\n", updated)
	if len(enrich.mrURLs) > 0 {
		sb.WriteString("mr_urls:\n")
		for _, u := range enrich.mrURLs {
			fmt.Fprintf(&sb, "  - %q\n", u)
		}
	}
	sb.WriteString("tags:\n")
	sb.WriteString("  - sources/jira\n")
	sb.WriteString("---\n\n")

	fmt.Fprintf(&sb, "# [%s] %s\n\n", issue.Key, issue.Fields.Summary)
	fmt.Fprintf(&sb, "**Link:** [Visualizar no Jira](https://%s/browse/%s)\n\n", domain, issue.Key)

	sb.WriteString("## Descrição\n")
	if issue.RenderedFields != nil && issue.RenderedFields.Description != "" {
		sb.WriteString(issue.RenderedFields.Description + "\n")
	} else {
		sb.WriteString("Sem descrição.\n")
	}

	if issue.RenderedFields != nil && len(issue.RenderedFields.Comment.Comments) > 0 {
		sb.WriteString("\n## Comentários\n")
		for _, c := range issue.RenderedFields.Comment.Comments {
			cDate := c.Created
			if len(cDate) > 10 {
				cDate = cDate[:10]
			}
			author := "Unknown"
			if c.Author != nil {
				author = c.Author.DisplayName
			}
			body := strings.ReplaceAll(c.Body, "\n", "\n  ")
			fmt.Fprintf(&sb, "- **%s (%s):**\n  %s\n", author, cDate, body)
		}
	}

	return sb.String()
}
