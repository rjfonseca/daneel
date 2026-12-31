//nolint:misspell
package dream

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMetacognition_PassAndBottlenecks(t *testing.T) {
	tempVault := t.TempDir()

	report := &FullDreamReport{
		Date:              "2026-09-18",
		GeneratedAt:       time.Now().Format(time.RFC3339),
		TotalFilesScanned: 150,
		FixedLinksCount:   5,
		BrokenLinksCount:  3,
		MissingMOCs:       []string{"notes/sistemas"},
		InboxTriaged: []InboxTriageItem{
			{File: "1.md"}, {File: "2.md"}, {File: "3.md"}, {File: "4.md"}, {File: "5.md"},
			{File: "6.md"}, {File: "7.md"}, {File: "8.md"}, {File: "9.md"}, {File: "10.md"},
		},
		TemporalAnalysis: &TemporalWindowData{
			DriftAlerts: []string{"Strategic time below target (20% vs 30%)"},
		},
	}

	timings := []StageTiming{
		{Name: "Phase 1: Deterministic Graph Hygiene", DurationMs: 40, ItemsCount: 150},
		{Name: "Phase 2: Strategic Telemetry & Radar", DurationMs: 30, ItemsCount: 4},
		{Name: "Phase 3: Zettelkasten Inbox Triage", DurationMs: 25, ItemsCount: 10},
	}

	metaRep := RunMetacognitivePass(tempVault, report, timings)
	if metaRep == nil {
		t.Fatalf("RunMetacognitivePass returned nil")
	}

	if metaRep.TotalDurationMs != 95 {
		t.Errorf("expected total duration 95ms, got %d", metaRep.TotalDurationMs)
	}

	// Verify bottlenecks flagged
	if len(metaRep.Bottlenecks) < 3 {
		t.Errorf("expected at least 3 bottlenecks (broken links, inbox density, missing MOCs), got %d", len(metaRep.Bottlenecks))
	}

	// Verify insights generated
	if len(metaRep.Insights) < 3 {
		t.Errorf("expected at least 3 insights, got %d", len(metaRep.Insights))
	}
}

func TestMetacognition_KnowledgeSynthesisInduction(t *testing.T) {
	tempVault := t.TempDir()

	report := &FullDreamReport{
		Date: "2026-09-18",
		EmergingConcepts: []EmergingConcept{
			{
				Title:   "Lock-Free RingBuffer",
				Context: "Estudo sobre estruturas de dados sem lock em Go para mensageria de alta vazão.",
			},
		},
		TemporalAnalysis: &TemporalWindowData{
			TopSystems: []string{"kafka-producer", "billing-gateway"},
		},
	}

	syntheses, err := InduceKnowledgeSyntheses(tempVault, report, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(syntheses) == 0 {
		t.Fatalf("expected at least 1 knowledge synthesis draft, got 0")
	}

	first := syntheses[0]
	if !strings.Contains(first.Title, "Lock-Free RingBuffer") {
		t.Errorf("expected synthesis title to reference emerging concept, got %s", first.Title)
	}

	if first.CreatedPath == "" {
		t.Errorf("expected CreatedPath to be populated when autoFix=true and dryRun=false")
	}

	// Check file written to disk
	absCreated := filepath.Join(tempVault, first.CreatedPath)
	data, err := os.ReadFile(absCreated)
	if err != nil {
		t.Fatalf("failed to read created synthesis draft: %v", err)
	}

	content := string(data)
	if !strings.Contains(content, "type: synthesis") {
		t.Errorf("expected synthesis to have OKF type: synthesis, got content:\n%s", content)
	}
}

func TestMetacognition_EvolutionLogAndDashboard(t *testing.T) {
	tempVault := t.TempDir()

	report := &FullDreamReport{
		Date:              "2026-09-18",
		GeneratedAt:       time.Now().Format(time.RFC3339),
		TotalFilesScanned: 80,
		FixedLinksCount:   2,
		BrokenLinksCount:  0,
		Metacognition: &MetacognitiveReport{
			TotalDurationMs: 120,
			Timings: []StageTiming{
				{Name: "Phase 1: Deterministic Graph Hygiene", DurationMs: 50, ItemsCount: 80},
				{Name: "Phase 2: Strategic Telemetry & Radar", DurationMs: 30, ItemsCount: 2},
				{Name: "Phase 3: Zettelkasten Inbox Triage", DurationMs: 20, ItemsCount: 1},
				{Name: "Phase 4: Metacognition & Self-Evaluation", DurationMs: 10, ItemsCount: 2},
				{Name: "Phase 5: Knowledge Synthesis Induction", DurationMs: 10, ItemsCount: 1},
			},
			Bottlenecks: []string{},
			Insights: []MetacognitiveInsight{
				{
					Category:        "synthesis",
					Observation:     "Cross-domain connection established between Kafka and Billing",
					Impact:          "New architectural opportunities mapped",
					SuggestedAction: "Review induced synthesis note",
				},
			},
			Syntheses: []SynthesisDraft{
				{
					Title:       "Synthesis: Kafka and Billing",
					Slug:        "kafka-billing-synthesis",
					CreatedPath: "notes/syntheses/kafka-billing-synthesis.md",
				},
			},
			EvolutionLogPath: "meta/guides/agent-evolution.md",
			InputTokens:      15000,
			CacheReadTokens:  3000,
			OutputTokens:     1200,
			EstimatedCostUSD: 0.0425,
			Model:            "gemini-pro",
		},
	}

	// 1. Test AppendEvolutionLog
	err := AppendEvolutionLog(tempVault, "2026-09-18", report)
	if err != nil {
		t.Fatalf("AppendEvolutionLog failed: %v", err)
	}

	logPath := filepath.Join(tempVault, "meta", "guides", "agent-evolution.md")
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("failed to read evolution log: %v", err)
	}

	logContent := string(data)
	if !strings.Contains(logContent, "Agent Evolution Log") {
		t.Errorf("expected evolution log header, got:\n%s", logContent)
	}
	if !strings.Contains(logContent, "120ms") {
		t.Errorf("expected evolution log to record duration 120ms, got:\n%s", logContent)
	}
	if !strings.Contains(logContent, "Induced Active Syntheses") {
		t.Errorf("expected evolution log to mention syntheses, got:\n%s", logContent)
	}
	if !strings.Contains(logContent, "FinOps & AI Consumption") || !strings.Contains(logContent, "15000 in") {
		t.Errorf("expected evolution log to contain FinOps token metrics, got:\n%s", logContent)
	}

	// 2. Test UpdateMetricsDashboard
	if err := UpdateMetricsDashboard(tempVault, report, 80); err != nil {
		t.Fatal(err)
	}
	dashPath := filepath.Join(tempVault, "meta", "metrics-dashboard.md")
	dashData, err := os.ReadFile(dashPath)
	if err != nil {
		t.Fatalf("failed to read dashboard: %v", err)
	}

	dashContent := string(dashData)
	if !strings.Contains(dashContent, "## 🧠 4. Metacognition & Autonomous Agent Evolution") {
		t.Errorf("expected dashboard to contain section 4 Metacognition, got:\n%s", dashContent)
	}
	if !strings.Contains(dashContent, "Total Cycle Time:** 120ms") {
		t.Errorf("expected dashboard to contain cycle duration, got:\n%s", dashContent)
	}
	if !strings.Contains(dashContent, "## 💰 5. Operational Telemetry, AI FinOps & Vault Usage") {
		t.Errorf("expected dashboard to contain section 5 FinOps & Vault Usage, got:\n%s", dashContent)
	}
}

func TestMetacognition_SkipsNoOpEvolutionLog(t *testing.T) {
	tempVault := t.TempDir()

	noOpReport := &FullDreamReport{
		Date:              "2026-11-25",
		TotalFilesScanned: 120,
		FixedLinksCount:   0,
		BrokenLinksCount:  0,
		Metacognition: &MetacognitiveReport{
			TotalDurationMs: 150,
			Timings: []StageTiming{
				{Name: "Phase 1: Deterministic Graph Hygiene", DurationMs: 140, ItemsCount: 120},
			},
		},
	}

	if err := AppendEvolutionLog(tempVault, "2026-11-25", noOpReport); err != nil {
		t.Fatalf("AppendEvolutionLog failed: %v", err)
	}

	logPath := filepath.Join(tempVault, "meta", "guides", "agent-evolution.md")
	if _, err := os.Stat(logPath); !os.IsNotExist(err) {
		t.Fatalf("expected no-op cycle not to create/append %s", logPath)
	}
}

func TestMetacognition_SkipsExistingSynthesisAndDuplicateDailyInsights(t *testing.T) {
	tempVault := t.TempDir()

	existingOnly := &FullDreamReport{
		Date:              "2026-12-31",
		TotalFilesScanned: 100,
		Metacognition: &MetacognitiveReport{
			TotalDurationMs: 50,
			Syntheses: []SynthesisDraft{
				{Title: "Already exists", Slug: "existing-note", CreatedPath: ""},
			},
		},
	}
	if err := AppendEvolutionLog(tempVault, "2026-12-31", existingOnly); err != nil {
		t.Fatalf("AppendEvolutionLog failed: %v", err)
	}
	logPath := filepath.Join(tempVault, "meta", "guides", "agent-evolution.md")
	if _, err := os.Stat(logPath); !os.IsNotExist(err) {
		t.Fatalf("expected existing-only synthesis not to create %s", logPath)
	}

	recurring := &FullDreamReport{
		Date:              "2026-12-31",
		TotalFilesScanned: 100,
		Metacognition: &MetacognitiveReport{
			TotalDurationMs: 60,
			Insights: []MetacognitiveInsight{
				{Category: "performance", Observation: "A below 30%", SuggestedAction: "Focus on A"},
				{Category: "performance", Observation: "C above 30%", SuggestedAction: "Reduce C"},
			},
		},
	}
	if err := AppendEvolutionLog(tempVault, "2026-12-31", recurring); err != nil {
		t.Fatalf("first AppendEvolutionLog failed: %v", err)
	}
	firstBytes, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read log failed: %v", err)
	}

	// Same date + identical recurring insights -> skip append.
	if err := AppendEvolutionLog(tempVault, "2026-12-31", recurring); err != nil {
		t.Fatalf("second AppendEvolutionLog failed: %v", err)
	}
	secondBytes, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read log failed: %v", err)
	}
	if string(secondBytes) != string(firstBytes) {
		t.Errorf("expected duplicate daily insight cycle to be skipped, file changed:\n%s", string(secondBytes))
	}

	// Next date -> append new daily entry.
	if err := AppendEvolutionLog(tempVault, "2027-01-01", recurring); err != nil {
		t.Fatalf("next day AppendEvolutionLog failed: %v", err)
	}
	thirdBytes, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read log failed: %v", err)
	}
	if !strings.Contains(string(thirdBytes), "## [2027-01-01]") {
		t.Errorf("expected next-day entry to be appended, got:\n%s", string(thirdBytes))
	}
}

func TestUpdateMetricsDashboard_SkipsTimestampOnlyRewrite(t *testing.T) {
	t.Setenv("DANEEL_VAULT_PATH", "")
	t.Setenv("DANEEL_CONFIG", "")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	tempVault := t.TempDir()
	rep1 := &FullDreamReport{
		Date:            "2026-12-31",
		GeneratedAt:     "2026-12-31T08:00:00-03:00",
		FixedLinksCount: 0,
		Metacognition:   &MetacognitiveReport{TotalDurationMs: 100},
	}
	if err := UpdateMetricsDashboard(tempVault, rep1, 50); err != nil {
		t.Fatalf("first UpdateMetricsDashboard failed: %v", err)
	}
	dashPath := filepath.Join(tempVault, "meta", "metrics-dashboard.md")
	firstBytes, err := os.ReadFile(dashPath)
	if err != nil {
		t.Fatalf("read dashboard failed: %v", err)
	}

	rep2 := &FullDreamReport{
		Date:            "2026-12-31",
		GeneratedAt:     "2026-12-31T09:00:00-03:00",
		FixedLinksCount: 0,
		Metacognition:   &MetacognitiveReport{TotalDurationMs: 250},
	}
	if err := UpdateMetricsDashboard(tempVault, rep2, 50); err != nil {
		t.Fatalf("second UpdateMetricsDashboard failed: %v", err)
	}
	secondBytes, err := os.ReadFile(dashPath)
	if err != nil {
		t.Fatalf("read dashboard failed: %v", err)
	}
	if string(secondBytes) != string(firstBytes) {
		t.Errorf("expected timestamp-only dashboard rewrite to be skipped")
	}

	rep3 := &FullDreamReport{
		Date:            "2026-12-31",
		GeneratedAt:     "2026-12-31T10:00:00-03:00",
		FixedLinksCount: 2,
		Metacognition:   &MetacognitiveReport{TotalDurationMs: 300},
	}
	if err := UpdateMetricsDashboard(tempVault, rep3, 50); err != nil {
		t.Fatalf("third UpdateMetricsDashboard failed: %v", err)
	}
	thirdBytes, err := os.ReadFile(dashPath)
	if err != nil {
		t.Fatalf("read dashboard failed: %v", err)
	}
	if !strings.Contains(string(thirdBytes), "2 links fixed") {
		t.Errorf("expected real metric change to update dashboard, got:\n%s", string(thirdBytes))
	}
}

func TestUpdateMetricsDashboard_PopulatesArchetypePercentages(t *testing.T) {
	t.Setenv("DANEEL_VAULT_PATH", "")
	t.Setenv("DANEEL_CONFIG", "")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	tempVault := t.TempDir()
	dailyDir := filepath.Join(tempVault, "daily")
	if err := os.MkdirAll(dailyDir, 0750); err != nil {
		t.Fatal(err)
	}
	dailyContent := `---
type: daily
tempo-A_Estrategico: 1.0
tempo-B_ImpactoLocal: 0.5
tempo-C_GlueWork: 0.67
tempo-E_Overhead: 3.5
---
# 2026-12-22
`
	if err := os.WriteFile(filepath.Join(dailyDir, "2026-12-22.md"), []byte(dailyContent), 0600); err != nil {
		t.Fatal(err)
	}

	ta, err := AnalyzeTemporalWindow(tempVault, "2026-12-22", 7)
	if err != nil {
		t.Fatalf("AnalyzeTemporalWindow failed: %v", err)
	}

	report := &FullDreamReport{
		Date:             "2026-12-22",
		GeneratedAt:      time.Now().Format(time.RFC3339),
		TemporalAnalysis: ta,
	}
	if err := UpdateMetricsDashboard(tempVault, report, 10); err != nil {
		t.Fatalf("UpdateMetricsDashboard failed: %v", err)
	}

	dashData, err := os.ReadFile(filepath.Join(tempVault, "meta", "metrics-dashboard.md"))
	if err != nil {
		t.Fatalf("read dashboard failed: %v", err)
	}
	dash := string(dashData)
	if !strings.Contains(dash, "5.7h") {
		t.Errorf("expected dashboard to contain %q, got:\n%s", "5.7h", dash)
	}
	wantByCode := map[string]string{
		"[A]": "17.6%",
		"[B]": "8.8%",
		"[C]": "11.8%",
		"[E]": "61.7%",
	}
	for code, pct := range wantByCode {
		found := false
		for _, line := range strings.Split(dash, "\n") {
			if strings.Contains(line, "**"+code) {
				found = true
				if !strings.Contains(line, pct) {
					t.Errorf("expected %s line to contain %q, got: %s", code, pct, line)
				}
				if strings.Contains(line, "0.0%") {
					t.Errorf("expected non-zero percentage on %s line, got: %s", code, line)
				}
			}
		}
		if !found {
			t.Errorf("expected dashboard line for %s, got:\n%s", code, dash)
		}
	}
}

func TestDiscoverEmergingConcepts_FiltersNoiseAndLongProse(t *testing.T) {
	tempVault := t.TempDir()
	dailyDir := filepath.Join(tempVault, "daily")
	_ = os.MkdirAll(dailyDir, 0750)
	content := `# 2026-12-23

## 🧠 Conhecimento & Descobertas
- **Event Sourcing**: pattern for append-only state transitions across distributed services
- Lock-Free RingBuffer
- lock-free ringbuffer
- [x] Read blog post about queues
- [ ] Check benchmark numbers later
- https://example.com/some/very/long/documentation/path
- [aqui](https://example.com/doc)
- This is a very long free-form prose sentence explaining what happened during the afternoon debugging session with [some external link](https://example.com/long) and lots of trailing context
`
	_ = os.WriteFile(filepath.Join(dailyDir, "2026-12-23.md"), []byte(content), 0600)

	concepts := DiscoverEmergingConcepts(tempVault, "2026-12-23")
	if len(concepts) != 2 {
		t.Fatalf("expected exactly 2 clean concepts, got %d: %+v", len(concepts), concepts)
	}
	if concepts[0].Title != "Event Sourcing" {
		t.Errorf("expected first concept 'Event Sourcing', got %q", concepts[0].Title)
	}
	if concepts[1].Title != "Lock-Free RingBuffer" {
		t.Errorf("expected second concept 'Lock-Free RingBuffer', got %q", concepts[1].Title)
	}
}

func TestInduceKnowledgeSyntheses_CapsSlugLengthAndDeduplicates(t *testing.T) {
	tempVault := t.TempDir()
	sintesesDir := filepath.Join(tempVault, "notes", "sinteses")
	_ = os.MkdirAll(sintesesDir, 0750)

	report := &FullDreamReport{
		Date: "2026-12-23",
		EmergingConcepts: []EmergingConcept{
			{
				Title:   "Arquitetura de Observabilidade Distribuída: \"Métricas\" e Telemetria Avançada",
				Context: "Notes on distributed observability.",
			},
		},
		TemporalAnalysis: &TemporalWindowData{
			TopSystems: []string{"kafka-producer (3)", "billing-gateway (2)"},
		},
	}

	drafts1, err := InduceKnowledgeSyntheses(tempVault, report, true, false)
	if err != nil {
		t.Fatalf("first InduceKnowledgeSyntheses failed: %v", err)
	}
	if len(drafts1) != 2 {
		t.Fatalf("expected 2 drafts, got %d: %+v", len(drafts1), drafts1)
	}
	if len(drafts1[0].Slug) > 60 {
		t.Errorf("expected concept slug <= 60 chars, got %d (%q)", len(drafts1[0].Slug), drafts1[0].Slug)
	}
	if strings.HasSuffix(drafts1[0].Slug, "-") {
		t.Errorf("slug must not end with hyphen: %q", drafts1[0].Slug)
	}
	wantPairSlug := "billing-gateway-kafka-producer-interoperability"
	if drafts1[1].Slug != wantPairSlug {
		t.Errorf("expected canonical pair slug %q, got %q", wantPairSlug, drafts1[1].Slug)
	}

	// Verify YAML title is safely quoted (contains quotes/colon)
	firstBytes, err := os.ReadFile(filepath.Join(tempVault, drafts1[0].CreatedPath))
	if err != nil {
		t.Fatalf("read first synthesis failed: %v", err)
	}
	if !strings.Contains(string(firstBytes), `title: "`) || strings.Contains(string(firstBytes), `""Métricas""`) {
		t.Errorf("expected properly escaped YAML title, got:\n%s", string(firstBytes))
	}

	// Re-run with updated mention counts -> must NOT create duplicate files
	report.TemporalAnalysis.TopSystems = []string{"billing-gateway (7)", "kafka-producer (5)"}
	drafts2, err := InduceKnowledgeSyntheses(tempVault, report, true, false)
	if err != nil {
		t.Fatalf("second InduceKnowledgeSyntheses failed: %v", err)
	}
	for _, d := range drafts2 {
		if d.CreatedPath != "" {
			t.Errorf("expected no duplicate synthesis file on rerun, got CreatedPath=%q", d.CreatedPath)
		}
	}

	entries, _ := os.ReadDir(sintesesDir)
	if len(entries) != 2 {
		t.Fatalf("expected exactly 2 synthesis files in notes/sinteses, got %d", len(entries))
	}
}

func TestSyncMOCs_IdempotentWithBracketedTitles(t *testing.T) {
	tempVault := t.TempDir()
	sintesesDir := filepath.Join(tempVault, "notes", "sinteses")
	_ = os.MkdirAll(sintesesDir, 0750)
	_ = os.WriteFile(
		filepath.Join(sintesesDir, "sample-note.md"),
		[]byte("# 🌐 Síntese: [API Gateway](https://example.com) e [Auth]\n"),
		0600,
	)

	if _, err := SyncMOCs(tempVault, true); err != nil {
		t.Fatalf("first SyncMOCs failed: %v", err)
	}
	if _, err := SyncMOCs(tempVault, true); err != nil {
		t.Fatalf("second SyncMOCs failed: %v", err)
	}

	mocBytes, err := os.ReadFile(filepath.Join(sintesesDir, "moc-sinteses.md"))
	if err != nil {
		t.Fatalf("read moc-sinteses.md failed: %v", err)
	}
	moc := string(mocBytes)
	if count := strings.Count(moc, "sample-note.md"); count != 1 {
		t.Fatalf("expected sample-note.md referenced exactly once in moc-sinteses.md, got %d:\n%s", count, moc)
	}
	if strings.Contains(moc, "[[") || strings.Contains(moc, "[API Gateway](") {
		t.Errorf("expected sanitized link title without nested brackets, got:\n%s", moc)
	}
}

func TestSyncPeopleInteractionsFromDaily_EnglishAndLegacy(t *testing.T) {
	t.Run("canonical English vault", func(t *testing.T) {
		vault := t.TempDir()
		peopleDir := filepath.Join(vault, "notes", "people")
		dailyDir := filepath.Join(vault, "daily")
		_ = os.MkdirAll(peopleDir, 0750)
		_ = os.MkdirAll(dailyDir, 0750)

		personPath := filepath.Join(peopleDir, "ada-lovelace.md")
		_ = os.WriteFile(personPath, []byte("# Ada Lovelace\n\n## 🤝 Recent Interaction History\n"), 0600)
		_ = os.WriteFile(filepath.Join(dailyDir, "2026-12-24.md"), []byte("# Daily\n- Aligned with [Ada Lovelace](../notes/people/ada-lovelace.md) on API roadmap.\n"), 0600)

		synced, err := SyncPeopleInteractionsFromDaily(vault, "2026-12-24")
		if err != nil {
			t.Fatalf("SyncPeopleInteractionsFromDaily failed: %v", err)
		}
		if len(synced) != 1 {
			t.Fatalf("expected 1 synced person, got %v", synced)
		}
		updated, _ := os.ReadFile(personPath)
		if !strings.Contains(string(updated), "[Daily Log](../../daily/2026-12-24.md)") {
			t.Errorf("expected English Daily Log link, got:\n%s", string(updated))
		}
	})

	t.Run("legacy Portuguese vault", func(t *testing.T) {
		vault := t.TempDir()
		peopleDir := filepath.Join(vault, "notes", "pessoas")
		dailyDir := filepath.Join(vault, "daily")
		_ = os.MkdirAll(peopleDir, 0750)
		_ = os.MkdirAll(dailyDir, 0750)

		personPath := filepath.Join(peopleDir, "alan-turing.md")
		_ = os.WriteFile(personPath, []byte("# Alan Turing\n\n## 🤝 Histórico de Interações\n"), 0600)
		_ = os.WriteFile(filepath.Join(dailyDir, "2026-12-24.md"), []byte("# Daily\n- Discussed design with [Alan Turing](../notes/pessoas/alan-turing.md).\n"), 0600)

		synced, err := SyncPeopleInteractionsFromDaily(vault, "2026-12-24")
		if err != nil {
			t.Fatalf("SyncPeopleInteractionsFromDaily failed: %v", err)
		}
		if len(synced) != 1 {
			t.Fatalf("expected 1 synced person, got %v", synced)
		}
		updated, _ := os.ReadFile(personPath)
		if !strings.Contains(string(updated), "[Daily Log](../../daily/2026-12-24.md)") {
			t.Errorf("expected Daily Log entry synced under legacy heading, got:\n%s", string(updated))
		}
	})
}
