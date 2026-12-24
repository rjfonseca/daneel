package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPathResolvers_FreshVaultReturnsCanonical(t *testing.T) {
	vault := t.TempDir()

	tests := []struct {
		name string
		got  string
		want string
	}{
		{"PeopleDir", PeopleDir(vault), "notes/people"},
		{"SystemsDir", SystemsDir(vault), "notes/systems"},
		{"SystemsMOCPath", SystemsMOCPath(vault), "notes/systems/moc-systems.md"},
		{"SynthesesDir", SynthesesDir(vault), "notes/syntheses"},
		{"ProcessesDir", ProcessesDir(vault), "notes/processes"},
		{"ActiveTicketsMOCPath", ActiveTicketsMOCPath(vault), "notes/processes/moc-active-tickets.md"},
		{"OrganizationDir", OrganizationDir(vault), "notes/organization"},
		{"WorkspaceMOCPath", WorkspaceMOCPath(vault), "notes/organization/moc-workspace-work.md"},
		{"CareerDir", CareerDir(vault), "notes/career"},
		{"EvaluationsDir", EvaluationsDir(vault), "notes/career/evaluations"},
		{"WeeklySummaryPath", WeeklySummaryPath(vault, 2026), "notes/career/weekly-summary-2026.md"},
		{"MeetingsDir", MeetingsDir(vault), "sources/meetings"},
		{"GuidesDir", GuidesDir(vault), "meta/guides"},
		{"EvolutionLogPath", EvolutionLogPath(vault), "meta/guides/agent-evolution.md"},
		{"LearningsGuidePath", LearningsGuidePath(vault), "meta/guides/agent-learnings.md"},
		{"MetricsDashboardPath", MetricsDashboardPath(vault), "meta/metrics-dashboard.md"},
		{"MasterMOCPath", MasterMOCPath(vault), "notes/moc-master-index.md"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if tc.got != tc.want {
				t.Errorf("got %q, want %q", tc.got, tc.want)
			}
		})
	}
}

func TestPathResolvers_LegacyVaultFallback(t *testing.T) {
	vault := t.TempDir()

	dirs := []string{
		"notes/pessoas",
		"notes/sistemas",
		"notes/sinteses",
		"notes/processos", //nolint:misspell // legacy Portuguese vault test
		"notes/organizacao",
		"notes/carreira/avaliacoes",
		"sources/reunioes",
		"meta/guias",
	}
	for _, d := range dirs {
		if err := os.MkdirAll(filepath.Join(vault, d), 0750); err != nil {
			t.Fatal(err)
		}
	}
	files := []string{
		"meta/guias/agente-evolucao.md",
		"meta/guias/aprendizados-agente.md",
		"meta/dashboard-metricas.md",
		"notes/moc-indice-geral.md",
		"notes/carreira/sumario-semanal-atividades-impactos-2026.md",
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(vault, f), []byte("# test\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}

	if got := PeopleDir(vault); got != "notes/pessoas" {
		t.Errorf("PeopleDir = %q, want notes/pessoas", got)
	}
	if got := SystemsMOCPath(vault); got != "notes/sistemas/moc-sistemas.md" {
		t.Errorf("SystemsMOCPath = %q, want notes/sistemas/moc-sistemas.md", got)
	}
	if got := ActiveTicketsMOCPath(vault); got != "notes/processos/moc-tickets-ativos.md" { //nolint:misspell // legacy Portuguese vault test
		t.Errorf("ActiveTicketsMOCPath = %q, want notes/processos/moc-tickets-ativos.md", got) //nolint:misspell // legacy Portuguese vault test
	}
	if got := WorkspaceMOCPath(vault); got != "notes/organizacao/moc-workspace-work.md" {
		t.Errorf("WorkspaceMOCPath = %q, want notes/organizacao/moc-workspace-work.md", got)
	}
	if got := EvaluationsDir(vault); got != "notes/carreira/avaliacoes" {
		t.Errorf("EvaluationsDir = %q, want notes/carreira/avaliacoes", got)
	}
	if got := WeeklySummaryPath(vault, 2027); got != "notes/carreira/sumario-semanal-atividades-impactos-2026.md" {
		t.Errorf("WeeklySummaryPath(2027) = %q, want 2026 legacy fallback", got)
	}
	if got := MeetingsDir(vault); got != "sources/reunioes" {
		t.Errorf("MeetingsDir = %q, want sources/reunioes", got)
	}
	if got := EvolutionLogPath(vault); got != "meta/guias/agente-evolucao.md" {
		t.Errorf("EvolutionLogPath = %q, want meta/guias/agente-evolucao.md", got)
	}
	if got := LearningsGuidePath(vault); got != "meta/guias/aprendizados-agente.md" {
		t.Errorf("LearningsGuidePath = %q, want meta/guias/aprendizados-agente.md", got)
	}
	if got := MetricsDashboardPath(vault); got != "meta/dashboard-metricas.md" {
		t.Errorf("MetricsDashboardPath = %q, want meta/dashboard-metricas.md", got)
	}
	if got := MasterMOCPath(vault); got != "notes/moc-indice-geral.md" {
		t.Errorf("MasterMOCPath = %q, want notes/moc-indice-geral.md", got)
	}
}

func TestPathResolvers_DualVaultPrefersCanonical(t *testing.T) {
	vault := t.TempDir()
	for _, d := range []string{"notes/people", "notes/pessoas", "meta/pessoas"} {
		if err := os.MkdirAll(filepath.Join(vault, d), 0750); err != nil {
			t.Fatal(err)
		}
	}

	if got := PeopleDir(vault); got != "notes/people" {
		t.Errorf("PeopleDir = %q, want notes/people", got)
	}
	all := AllPeopleDirs(vault)
	if len(all) != 3 {
		t.Fatalf("AllPeopleDirs len = %d, want 3", len(all))
	}
	if filepath.Base(all[0]) != "people" {
		t.Errorf("expected canonical dir first, got %s", all[0])
	}
}

func TestIsPeopleHelpers(t *testing.T) {
	if !IsPeoplePath("notes/people/ada.md") || !IsPeoplePath("notes/pessoas/ada.md") || !IsPeoplePath("meta/pessoas/ada.md") {
		t.Error("expected people paths to match")
	}
	if IsPeoplePath("notes/systems/api.md") {
		t.Error("unexpected match for non-people path")
	}
	if !IsPeopleMOC("moc-people.md") || !IsPeopleMOC("MOC-PESSOAS.MD") {
		t.Error("expected people MOC names to match")
	}
}

func TestLookupArchetypeHoursAndMetric(t *testing.T) {
	fmEN := map[string]interface{}{"time-A_Strategic": 3.5}
	if got := LookupArchetypeHours(fmEN, "A_Strategic"); got != 3.5 {
		t.Errorf("canonical EN lookup = %v, want 3.5", got)
	}
	if got := LookupArchetypeHours(fmEN, "A_Estrategico"); got != 3.5 {
		t.Errorf("alias PT->EN lookup = %v, want 3.5", got)
	}

	fmPT := map[string]interface{}{"tempo-A_Estrategico": 2.0, "tempo-B": "1.5"}
	if got := LookupArchetypeHours(fmPT, "A_Strategic"); got != 2.0 {
		t.Errorf("legacy PT lookup = %v, want 2.0", got)
	}
	if got := LookupArchetypeHours(fmPT, "B_LocalImpact"); got != 1.5 {
		t.Errorf("short code lookup = %v, want 1.5", got)
	}

	metrics := map[string]float64{"A_Estrategico": 42.0, "B": 31.0}
	if got := LookupArchetypeMetric(metrics, "A_Strategic"); got != 42.0 {
		t.Errorf("metric alias = %v, want 42.0", got)
	}
	if got := LookupArchetypeMetric(metrics, "B_LocalImpact"); got != 31.0 {
		t.Errorf("metric short code = %v, want 31.0", got)
	}
}
