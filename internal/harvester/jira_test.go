//nolint:revive // package comment not required
package harvester

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/rjfonseca/daneel/internal/config"
)

func TestJiraHarvester_DiscoversFlaggedExtractsMRsAndVersionsCache(t *testing.T) {
	var fieldDiscoveryCalls int
	var requestedFields []string
	fieldStatusCode := http.StatusOK

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/rest/api/3/myself":
			_, _ = w.Write([]byte(`{"displayName":"Ada Lovelace"}`))

		case "/rest/api/3/field":
			fieldDiscoveryCalls++
			if fieldStatusCode != http.StatusOK {
				w.WriteHeader(fieldStatusCode)
				_, _ = w.Write([]byte(`{"errorMessages":["forbidden"]}`))
				return
			}
			_, _ = w.Write([]byte(`[
				{"id":"summary","name":"Summary","schema":{"type":"string"}},
				{"id":"customfield_10021","name":"Flagged","schema":{"type":"array","custom":"com.atlassian.jira.plugin.system.customfieldtypes:multicheckboxes"}}
			]`))

		case "/rest/api/3/search/jql":
			var body struct {
				Fields []string `json:"fields"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			requestedFields = body.Fields

			_, _ = w.Write([]byte(`{
				"issues": [
					{
						"key": "PROJ-101",
						"fields": {
							"summary": "Fix webhook retry backoff",
							"status": {"name": "In Review"},
							"assignee": {"displayName": "Ada Lovelace"},
							"reporter": {"displayName": "Alan Turing"},
							"created": "2026-12-10T09:00:00.000-0300",
							"updated": "2026-12-18T10:00:00.000-0300",
							"statuscategorychangedate": "2026-12-16T14:22:05.123-0300",
							"customfield_10021": [{"self":"https://example.atlassian.net/opt/10019","value":"Impediment","id":"10019"}]
						},
						"renderedFields": {
							"description": "<p>See MR <a href=\"https://gitlab.example.com/platform/webhooks/-/merge_requests/42\">!42</a> and PR https://github.com/acme/webhooks/pull/99.</p>",
							"comment": {
								"comments": [
									{
										"author": {"displayName": "Alan Turing"},
										"created": "2026-12-17T11:00:00.000-0300",
										"body": "Duplicate ref https://gitlab.example.com/platform/webhooks/-/merge_requests/42 for review."
									}
								]
							}
						}
					},
					{
						"key": "PROJ-102",
						"fields": {
							"summary": "Clean up stale metrics",
							"status": {"name": "In Progress"},
							"assignee": {"displayName": "Ada Lovelace"},
							"reporter": {"displayName": "Ada Lovelace"},
							"created": "2026-12-12T09:00:00.000-0300",
							"updated": "2026-12-19T12:00:00.000-0300",
							"customfield_10021": []
						},
						"renderedFields": {
							"description": "<p>No MR linked yet.</p>",
							"comment": {"comments": []}
						}
					}
				]
			}`))

		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	vaultRoot := t.TempDir()

	// Seed legacy v1 cache (without __schema_version__) containing PROJ-101 with identical updated timestamp.
	cacheDir := filepath.Join(vaultRoot, ".daneel", "cache")
	if err := os.MkdirAll(cacheDir, 0750); err != nil {
		t.Fatal(err)
	}
	legacyCache := `{"PROJ-101":"2026-12-18T10:00:00.000-0300"}`
	cachePath := filepath.Join(cacheDir, "jira_harvest_cache.json")
	if err := os.WriteFile(cachePath, []byte(legacyCache), 0600); err != nil {
		t.Fatal(err)
	}

	hCfg := config.HarvesterConfig{
		Jira: &config.JiraConfig{
			Domain:                  "example.atlassian.net",
			Email:                   "ada@example.com",
			InReviewMaxBusinessDays: 2,
			Queries: []config.JiraQuery{
				{
					Name:      "Meus Tickets Ativos",
					JQL:       "assignee = currentUser() AND statusCategory != Done",
					TargetDir: "sources/jira/meus-ativos",
				},
			},
		},
	}

	jh := NewJiraHarvester(vaultRoot, "secret-token", hCfg)
	jh.baseURL = srv.URL
	jh.client.baseDelay = 0
	jh.nowFunc = func() time.Time { return time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC) } // Monday; 2026-12-16 (Wed) -> 3 business days

	// 1. First harvest MUST invalidate legacy v1 cache and reprocess both issues.
	stats1, err := jh.Harvest(context.Background())
	if err != nil {
		t.Fatalf("first Harvest failed: %v", err)
	}
	if fieldDiscoveryCalls != 1 {
		t.Errorf("expected 1 field discovery call, got %d", fieldDiscoveryCalls)
	}
	if stats1.DownloadedCount != 2 || stats1.SkippedCount != 0 {
		t.Fatalf("expected legacy cache reset to reprocess 2 issues (0 skipped), got downloaded=%d skipped=%d", stats1.DownloadedCount, stats1.SkippedCount)
	}

	// Verify discovered field ID and statuscategorychangedate were requested in JQL search.
	hasFlaggedField, hasStatusChanged := false, false
	for _, f := range requestedFields {
		if f == "customfield_10021" {
			hasFlaggedField = true
		}
		if f == "statuscategorychangedate" {
			hasStatusChanged = true
		}
	}
	if !hasFlaggedField || !hasStatusChanged {
		t.Fatalf("expected requested fields to include customfield_10021 and statuscategorychangedate, got %v", requestedFields)
	}

	// Verify PROJ-101 frontmatter: flagged, status_changed, deduplicated & sorted mr_urls.
	proj101Bytes, err := os.ReadFile(filepath.Join(vaultRoot, "sources", "jira", "meus-ativos", "PROJ-101.md"))
	if err != nil {
		t.Fatalf("read PROJ-101.md failed: %v", err)
	}
	proj101 := string(proj101Bytes)
	for _, want := range []string{
		"flagged: true",
		"status_changed: 2026-12-16",
		"mr_urls:\n  - \"https://github.com/acme/webhooks/pull/99\"\n  - \"https://gitlab.example.com/platform/webhooks/-/merge_requests/42\"",
	} {
		if !strings.Contains(proj101, want) {
			t.Errorf("PROJ-101.md missing %q, got:\n%s", want, proj101)
		}
	}

	// Verify PROJ-102 frontmatter: flagged false, empty status_changed, no mr_urls key.
	proj102Bytes, err := os.ReadFile(filepath.Join(vaultRoot, "sources", "jira", "meus-ativos", "PROJ-102.md"))
	if err != nil {
		t.Fatalf("read PROJ-102.md failed: %v", err)
	}
	proj102 := string(proj102Bytes)
	if !strings.Contains(proj102, "flagged: false") || !strings.Contains(proj102, `status_changed: ""`) {
		t.Errorf("PROJ-102.md unexpected flagged/status_changed frontmatter:\n%s", proj102)
	}
	if strings.Contains(proj102, "mr_urls:") {
		t.Errorf("expected mr_urls omitted when empty in PROJ-102.md:\n%s", proj102)
	}

	// Verify MOC visual markers (🚩 and ⏳ 3bd).
	mocBytes, err := os.ReadFile(filepath.Join(vaultRoot, "notes", "processos", "moc-tickets-ativos.md")) //nolint:misspell // canonical vault path
	if err != nil {
		t.Fatalf("read moc-tickets-ativos.md failed: %v", err)
	}
	moc := string(mocBytes)
	if !strings.Contains(moc, "🚩") || !strings.Contains(moc, "⏳ 3bd") {
		t.Errorf("expected MOC to display flagged and aging markers, got:\n%s", moc)
	}
	if !strings.Contains(moc, "- [PROJ-101](../../sources/jira/meus-ativos/PROJ-101.md) [In Review]") {
		t.Errorf("expected canonical MOC link format preserved, got:\n%s", moc)
	}

	// Verify cache schema version written as "2".
	cacheBytes, err := os.ReadFile(cachePath)
	if err != nil {
		t.Fatal(err)
	}
	var savedCache map[string]string
	if err := json.Unmarshal(cacheBytes, &savedCache); err != nil {
		t.Fatal(err)
	}
	if savedCache["__schema_version__"] != "2" {
		t.Fatalf("expected cache __schema_version__='2', got %+v", savedCache)
	}

	// 2. Second harvest with unchanged issues MUST hit cache.
	stats2, err := jh.Harvest(context.Background())
	if err != nil {
		t.Fatalf("second Harvest failed: %v", err)
	}
	if stats2.DownloadedCount != 0 || stats2.SkippedCount != 2 {
		t.Fatalf("expected second harvest cache hit (0 downloaded, 2 skipped), got downloaded=%d skipped=%d", stats2.DownloadedCount, stats2.SkippedCount)
	}

	// 3. Config override skips /rest/api/3/field discovery call.
	fieldDiscoveryCalls = 0
	hCfg.Jira.FlaggedFieldID = "customfield_99999"
	jhOverride := NewJiraHarvester(vaultRoot, "secret-token", hCfg)
	jhOverride.baseURL = srv.URL
	jhOverride.client.baseDelay = 0
	if _, err := jhOverride.Harvest(context.Background()); err != nil {
		t.Fatalf("override Harvest failed: %v", err)
	}
	if fieldDiscoveryCalls != 0 {
		t.Errorf("expected 0 field discovery calls when flagged_field_id is overridden, got %d", fieldDiscoveryCalls)
	}
	hasOverride := false
	for _, f := range requestedFields {
		if f == "customfield_99999" {
			hasOverride = true
		}
	}
	if !hasOverride {
		t.Errorf("expected customfield_99999 in requestedFields, got %v", requestedFields)
	}

	// 4. Safe fallback when /rest/api/3/field returns HTTP 403.
	hCfg.Jira.FlaggedFieldID = ""
	fieldStatusCode = http.StatusForbidden
	jhFallback := NewJiraHarvester(t.TempDir(), "secret-token", hCfg)
	jhFallback.baseURL = srv.URL
	jhFallback.client.baseDelay = 0
	statsFB, err := jhFallback.Harvest(context.Background())
	if err != nil {
		t.Fatalf("fallback Harvest on HTTP 403 failed: %v", err)
	}
	if statsFB.DownloadedCount != 2 {
		t.Fatalf("expected 2 issues harvested even without field discovery permission, got %d", statsFB.DownloadedCount)
	}
}

func TestJiraHelpers_ParseFlaggedAndExtractMRURLs(t *testing.T) {
	if !parseFlaggedField(json.RawMessage(`[{"value":"Impediment","id":"10019"}]`)) {
		t.Error("expected Impediment array to parse as flagged=true")
	}
	for _, raw := range []string{`null`, `[]`, ``, `{}`} {
		if parseFlaggedField(json.RawMessage(raw)) {
			t.Errorf("expected %s to parse as flagged=false", raw)
		}
	}

	issue := jiraIssue{
		RenderedFields: &jiraRenderedField{
			Description: `Check https://gitlab.example.com/org/repo/-/merge_requests/12 and https://gitlab.example.com/org/repo/-/merge_requests/12/diffs`,
			Comment: jiraRenderedCommentPg{
				Comments: []jiraRenderedComment{
					{Body: `Mirror PR: https://github.com/acme/repo/pull/7?tab=files`},
				},
			},
		},
	}
	got := extractMRURLs(issue)
	want := []string{
		"https://github.com/acme/repo/pull/7",
		"https://gitlab.example.com/org/repo/-/merge_requests/12",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("extractMRURLs() = %v, want %v", got, want)
	}
}
