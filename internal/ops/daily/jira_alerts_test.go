package daily_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rjfonseca/daneel/internal/config"
	"github.com/rjfonseca/daneel/internal/dream"
	"github.com/rjfonseca/daneel/internal/ops/daily"
)

func TestBusinessDaysBetween(t *testing.T) {
	tests := []struct {
		name string
		from string
		to   string
		want int
	}{
		{"friday to monday is 1 business day", "2026-12-18", "2026-12-21", 1},
		{"monday to thursday is 3 business days", "2026-12-21", "2026-12-24", 3},
		{"wednesday to friday is 2 business days", "2026-12-16", "2026-12-18", 2},
		{"wednesday to monday is 3 business days", "2026-12-16", "2026-12-21", 3},
		{"same day is 0", "2026-12-21", "2026-12-21", 0},
		{"saturday to sunday is 0", "2026-12-19", "2026-12-20", 0},
		{"reversed dates is 0", "2026-12-22", "2026-12-18", 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			from, err := time.Parse("2006-01-02", tc.from)
			if err != nil {
				t.Fatal(err)
			}
			to, err := time.Parse("2006-01-02", tc.to)
			if err != nil {
				t.Fatal(err)
			}
			if got := daily.BusinessDaysBetween(from, to); got != tc.want {
				t.Fatalf("BusinessDaysBetween(%s, %s) = %d, want %d", tc.from, tc.to, got, tc.want)
			}
		})
	}
}

func TestScanActiveJiraAlerts_FlaggedPriorityInReviewAgingAndLegacyFallback(t *testing.T) {
	vaultRoot := t.TempDir()
	mocDir := filepath.Join(vaultRoot, "notes", "processos") //nolint:misspell // canonical vault path
	jiraDir := filepath.Join(vaultRoot, "sources", "jira", "meus-ativos")
	otherDir := filepath.Join(vaultRoot, "sources", "jira", "outros")
	for _, d := range []string{mocDir, jiraDir, otherDir} {
		if err := os.MkdirAll(d, 0750); err != nil {
			t.Fatal(err)
		}
	}

	moc := `# 📌 MOC: Tickets Ativos

## 🚀 Meus Tickets Ativos
- [PROJ-101](../../sources/jira/meus-ativos/PROJ-101.md) [In Progress] 🚩 — Blocked database migration
- [PROJ-102](../../sources/jira/meus-ativos/PROJ-102.md) [In Review] ⏳ 3bd — Add webhook retry
- [PROJ-103](../../sources/jira/meus-ativos/PROJ-103.md) [In Review] — Fresh review ticket
- [PROJ-104](../../sources/jira/meus-ativos/PROJ-104.md) [In Review] — Legacy ticket without new fields

## 🚀 Other Query
- [PROJ-999](../../sources/jira/outros/PROJ-999.md) [In Progress] 🚩 — Should be ignored
`
	if err := os.WriteFile(filepath.Join(mocDir, "moc-tickets-ativos.md"), []byte(moc), 0600); err != nil {
		t.Fatal(err)
	}

	writeTicket := func(dir, name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}

	writeTicket(jiraDir, "PROJ-101.md", `---
type: source
subtipo: ticket-jira
id: PROJ-101
status: In Progress
flagged: true
status_changed: 2026-12-20
updated: 2026-12-20
mr_urls:
  - "https://gitlab.example.com/platform/db/-/merge_requests/12"
---

# [PROJ-101] Blocked database migration

**Link:** [Visualizar no Jira](https://example.atlassian.net/browse/PROJ-101)
`)
	writeTicket(jiraDir, "PROJ-102.md", `---
type: source
subtipo: ticket-jira
id: PROJ-102
status: In Review
flagged: false
status_changed: 2026-12-16
updated: 2026-12-19
mr_urls:
  - "https://github.com/acme/webhooks/pull/99"
---

# [PROJ-102] Add webhook retry

**Link:** [Visualizar no Jira](https://example.atlassian.net/browse/PROJ-102)
`)
	writeTicket(jiraDir, "PROJ-103.md", `---
type: source
subtipo: ticket-jira
id: PROJ-103
status: In Review
flagged: false
status_changed: 2026-12-18
updated: 2026-12-18
---

# [PROJ-103] Fresh review ticket

**Link:** [Visualizar no Jira](https://example.atlassian.net/browse/PROJ-103)
`)
	// Legacy file missing flagged, status_changed, and mr_urls
	writeTicket(jiraDir, "PROJ-104.md", `---
type: source
subtipo: ticket-jira
id: PROJ-104
status: In Review
updated: 2026-12-15
---

# [PROJ-104] Legacy ticket without new fields

**Link:** [Visualizar no Jira](https://example.atlassian.net/browse/PROJ-104)
`)
	writeTicket(otherDir, "PROJ-999.md", `---
type: source
subtipo: ticket-jira
id: PROJ-999
status: In Progress
flagged: true
updated: 2026-12-15
---

# [PROJ-999] Should be ignored
`)

	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC) // Monday
	cfg := &config.Config{
		Vault: config.VaultConfig{Owner: "Ada Lovelace"},
		Harvester: config.HarvesterConfig{
			Jira: &config.JiraConfig{
				Domain:                  "example.atlassian.net",
				InReviewMaxBusinessDays: 2,
			},
		},
	}

	alerts := daily.ScanActiveJiraAlerts(vaultRoot, cfg, now)
	if len(alerts) != 3 {
		t.Fatalf("expected 3 alerts (PROJ-101, PROJ-104, PROJ-102), got %d: %+v", len(alerts), alerts)
	}

	// Flagged ticket MUST be first.
	if alerts[0].Key != "PROJ-101" || !alerts[0].Flagged {
		t.Fatalf("expected flagged PROJ-101 first, got %+v", alerts[0])
	}
	if !strings.Contains(alerts[0].Message, "https://example.atlassian.net/browse/PROJ-101") ||
		!strings.Contains(alerts[0].Message, "https://gitlab.example.com/platform/db/-/merge_requests/12") {
		t.Errorf("expected Jira and MR links in PROJ-101 message, got %q", alerts[0].Message)
	}

	// Legacy fallback PROJ-104 (4 business days) should precede PROJ-102 (3 business days).
	if alerts[1].Key != "PROJ-104" || alerts[1].BusinessDaysStale != 4 {
		t.Errorf("expected legacy PROJ-104 (4bd) second, got %+v", alerts[1])
	}
	if alerts[2].Key != "PROJ-102" || alerts[2].BusinessDaysStale != 3 {
		t.Errorf("expected PROJ-102 (3bd) third, got %+v", alerts[2])
	}
	if !strings.Contains(alerts[2].Message, "https://github.com/acme/webhooks/pull/99") {
		t.Errorf("expected GitHub PR URL in PROJ-102 message, got %q", alerts[2].Message)
	}

	// Verify RunMorningWithOptions prepends Jira alerts ahead of dream alerts.
	_ = dream.AppendHandoffEventAt(vaultRoot, dream.HandoffEvent{
		Kind:      dream.HandoffKindDreamCycle,
		Timestamp: now.Add(-1 * time.Hour).Format(time.RFC3339),
		Date:      "2026-12-21",
		Alerts:    []string{"Regular dream alert"},
	}, now)
	mRep, err := daily.RunMorningWithOptions(vaultRoot, "2026-12-21", cfg, daily.MorningOptions{
		DryRun: true,
		Now:    now,
	})
	if err != nil {
		t.Fatalf("RunMorningWithOptions failed: %v", err)
	}
	if len(mRep.JiraAlerts) != 3 {
		t.Fatalf("expected 3 JiraAlerts in MorningReport, got %d", len(mRep.JiraAlerts))
	}
	if len(mRep.Alerts) < 4 || !strings.Contains(mRep.Alerts[0], "PROJ-101") || mRep.Alerts[len(mRep.Alerts)-1] != "Regular dream alert" {
		t.Fatalf("expected Jira alerts prepended before dream alerts, got %#v", mRep.Alerts)
	}

	// Verify RunEveningWithOptions populates JiraAlerts.
	dailyDir := filepath.Join(vaultRoot, "daily")
	_ = os.MkdirAll(dailyDir, 0750)
	_ = os.WriteFile(filepath.Join(dailyDir, "2026-12-21.md"), []byte("---\ntype: daily\n---\n# 2026-12-21\n"), 0600)
	eRep, err := daily.RunEveningWithOptions(vaultRoot, "2026-12-21", cfg, now)
	if err != nil {
		t.Fatalf("RunEveningWithOptions failed: %v", err)
	}
	if len(eRep.JiraAlerts) != 3 {
		t.Fatalf("expected 3 JiraAlerts in EveningReport, got %d", len(eRep.JiraAlerts))
	}
}
