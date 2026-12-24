package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rjfonseca/daneel/internal/config"
	"github.com/rjfonseca/daneel/internal/dream"
	"github.com/rjfonseca/daneel/internal/ops/daily"
)

func TestHandoffRecordAndSummaryCLI(t *testing.T) {
	tempVault := t.TempDir()
	cfg = &config.Config{
		VaultPath: tempVault,
		Vault: config.VaultConfig{
			Owner: "Ada Lovelace",
		},
	}
	defer func() {
		cfg = nil
		jsonOut = false
		handoffKind = "agent_action"
		handoffSummary = ""
		handoffActions = nil
		handoffInbox = nil
		handoffAlerts = nil
		handoffResolvedAlerts = nil
		handoffAppendEvo = false
		handoffSince = ""
		handoffDate = ""
	}()

	// 1. Record an evening closure with --append-evolution
	handoffKind = string(dream.HandoffKindEveningClosure)
	handoffSummary = "Completed end-of-day telemetry and promoted architecture note"
	handoffActions = []string{"Created notes/arch/boundaries.md", "Reconciled 6.0h"}
	handoffResolvedAlerts = []string{"Pending refactoring"}
	handoffAppendEvo = true
	jsonOut = true

	recOut, err := captureStdout(t, func() error {
		return handoffRecordCmd.RunE(handoffRecordCmd, nil)
	})
	if err != nil {
		t.Fatalf("handoff record failed: %v", err)
	}
	if !strings.Contains(recOut, `"kind": "evening_closure"`) {
		t.Errorf("expected evening_closure in record JSON output, got: %s", recOut)
	}

	// Verify meta/guides/agent-evolution.md was appended
	evoBytes, err := os.ReadFile(filepath.Join(tempVault, "meta", "guides", "agent-evolution.md"))
	if err != nil {
		t.Fatalf("expected agent-evolution.md to be created: %v", err)
	}
	if !strings.Contains(string(evoBytes), "Completed end-of-day telemetry and promoted architecture note") {
		t.Errorf("expected summary in evolution log, got:\n%s", string(evoBytes))
	}

	// 2. Append an automated dream cycle event afterwards (simulating next-morning REM tick)
	if err := dream.AppendHandoffEvent(tempVault, dream.HandoffEvent{
		Kind:         dream.HandoffKindDreamCycle,
		Date:         "2026-11-25",
		FilesScanned: 42,
		FixedLinks:   1,
	}); err != nil {
		t.Fatalf("append dream cycle failed: %v", err)
	}

	// 3. Summary must include BOTH evening closure and the subsequent REM cycle without creating daily/
	handoffDate = "2026-11-25"
	jsonOut = true
	sumOut, err := captureStdout(t, func() error {
		return handoffSummaryCmd.RunE(handoffSummaryCmd, nil)
	})
	if err != nil {
		t.Fatalf("handoff summary failed: %v", err)
	}

	var rep daily.MorningReport
	if err := json.Unmarshal([]byte(sumOut), &rep); err != nil {
		t.Fatalf("unmarshal handoff summary JSON failed: %v (raw: %s)", err, sumOut)
	}
	if len(rep.EveningSummaries) != 1 || !strings.Contains(rep.EveningSummaries[0], "Completed end-of-day telemetry") {
		t.Errorf("expected evening summary preserved in cumulative summary, got %v", rep.EveningSummaries)
	}
	if rep.DreamCyclesCount != 1 {
		t.Errorf("expected DreamCyclesCount=1, got %d", rep.DreamCyclesCount)
	}
	if _, err := os.Stat(filepath.Join(tempVault, "daily", "2026-11-25.md")); !os.IsNotExist(err) {
		t.Errorf("handoff summary must be read-only and not create daily/2026-11-25.md")
	}
}

func TestHandoffRecordCLI_PreservesCommasInActions(t *testing.T) {
	tempVault := t.TempDir()
	cfg = &config.Config{
		VaultPath: tempVault,
		Vault: config.VaultConfig{
			Owner: "Ada Lovelace",
		},
	}
	defer func() {
		cfg = nil
		jsonOut = false
		handoffKind = "agent_action"
		handoffSummary = ""
		handoffActions = nil
		handoffInbox = nil
		handoffAlerts = nil
		handoffResolvedAlerts = nil
		handoffAppendEvo = false
		handoffSince = ""
		handoffDate = ""
		for _, fn := range []string{"action", "inbox", "alert", "resolved-alert", "kind", "summary", "append-evolution"} {
			if f := handoffRecordCmd.Flags().Lookup(fn); f != nil {
				f.Changed = false
			}
		}
	}()

	handoffActions = nil
	handoffInbox = nil
	handoffAlerts = nil
	handoffResolvedAlerts = nil
	handoffAppendEvo = false

	args := []string{
		"--kind", "evening_closure",
		"--summary", "Evening wrap-up",
		"--action", "Weekly summary updated (partial), December row, PROJ-101 closed",
		"--action", "Second action, with comma",
		"--append-evolution",
	}
	if err := handoffRecordCmd.Flags().Parse(args); err != nil {
		t.Fatalf("flag parse failed: %v", err)
	}
	jsonOut = true
	if _, err := captureStdout(t, func() error {
		return handoffRecordCmd.RunE(handoffRecordCmd, nil)
	}); err != nil {
		t.Fatalf("handoff record failed: %v", err)
	}

	handoffDate = "2026-12-23"
	sumOut, err := captureStdout(t, func() error {
		return handoffSummaryCmd.RunE(handoffSummaryCmd, nil)
	})
	if err != nil {
		t.Fatalf("handoff summary failed: %v", err)
	}

	var rep daily.MorningReport
	if err := json.Unmarshal([]byte(sumOut), &rep); err != nil {
		t.Fatalf("unmarshal summary failed: %v (raw: %s)", err, sumOut)
	}

	// Expect 1 evening closure summary line + 2 intact action items = 3 entries total
	want1 := "Weekly summary updated (partial), December row, PROJ-101 closed"
	want2 := "Second action, with comma"
	found1, found2 := false, false
	for _, a := range rep.AutonomousActions {
		if a == want1 {
			found1 = true
		}
		if a == want2 {
			found2 = true
		}
	}
	if !found1 || !found2 {
		t.Fatalf("expected intact comma-containing actions in summary, got: %#v", rep.AutonomousActions)
	}
}

func TestHandoffSummaryCLI_SurfacesFlaggedJiraAlertsFirst(t *testing.T) {
	tempVault := t.TempDir()
	mocDir := filepath.Join(tempVault, "notes", "processos") //nolint:misspell // canonical vault path
	jiraDir := filepath.Join(tempVault, "sources", "jira", "meus-ativos")
	for _, d := range []string{mocDir, jiraDir} {
		_ = os.MkdirAll(d, 0750)
	}
	_ = os.WriteFile(filepath.Join(mocDir, "moc-tickets-ativos.md"), []byte("## 🚀 Meus Tickets Ativos\n- [PROJ-77](../../sources/jira/meus-ativos/PROJ-77.md) [In Progress] 🚩 — Impediment\n"), 0600)
	_ = os.WriteFile(filepath.Join(jiraDir, "PROJ-77.md"), []byte("---\ntype: source\nid: PROJ-77\nstatus: In Progress\nflagged: true\nupdated: 2026-12-20\n---\n# [PROJ-77] Impediment\n**Link:** [Visualizar no Jira](https://example.atlassian.net/browse/PROJ-77)\n"), 0600)

	_ = dream.AppendHandoffEvent(tempVault, dream.HandoffEvent{
		Kind:   dream.HandoffKindDreamCycle,
		Date:   "2026-12-23",
		Alerts: []string{"Regular dream alert"},
	})

	cfg = &config.Config{
		VaultPath: tempVault,
		Vault:     config.VaultConfig{Owner: "Ada Lovelace"},
	}
	handoffDate = "2026-12-23"
	jsonOut = true
	defer func() {
		cfg = nil
		handoffDate = ""
		jsonOut = false
	}()

	sumOut, err := captureStdout(t, func() error {
		return handoffSummaryCmd.RunE(handoffSummaryCmd, nil)
	})
	if err != nil {
		t.Fatalf("handoff summary failed: %v", err)
	}

	var rep daily.MorningReport
	if err := json.Unmarshal([]byte(sumOut), &rep); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if len(rep.JiraAlerts) != 1 || rep.JiraAlerts[0].Key != "PROJ-77" {
		t.Fatalf("expected PROJ-77 in jira_alerts, got %+v", rep.JiraAlerts)
	}
	if len(rep.Alerts) < 2 || !strings.Contains(rep.Alerts[0], "PROJ-77") {
		t.Fatalf("expected flagged Jira alert at top of alerts, got %#v", rep.Alerts)
	}
}
