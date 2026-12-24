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

func TestPathResolvers_ConfigOverridesAndParentCascade(t *testing.T) {
	vault := t.TempDir()
	cfgYAML := `vault:
  paths:
    people: "team/members"
    systems: "arch/services"
    syntheses: "notes/insights"
    processes: "ops/workflows"
    organization: "org/hub"
    career: "growth/track"
    meetings: "logs/calls"
    guides: "meta/playbooks"
    metrics_dashboard: "dashboards/main.md"
    master_moc: "index.md"
`
	if err := os.WriteFile(filepath.Join(vault, ".daneel.yaml"), []byte(cfgYAML), 0600); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"team/members", "logs/calls", "notes/people"} {
		if err := os.MkdirAll(filepath.Join(vault, d), 0750); err != nil {
			t.Fatal(err)
		}
	}

	checks := []struct {
		name string
		got  string
		want string
	}{
		{"PeopleDir", PeopleDir(vault), "team/members"},
		{"SystemsDir", SystemsDir(vault), "arch/services"},
		{"SystemsMOCPath cascade", SystemsMOCPath(vault), "arch/services/moc-systems.md"},
		{"SynthesesDir", SynthesesDir(vault), "notes/insights"},
		{"ProcessesDir", ProcessesDir(vault), "ops/workflows"},
		{"ActiveTicketsMOCPath cascade", ActiveTicketsMOCPath(vault), "ops/workflows/moc-active-tickets.md"},
		{"OrganizationDir", OrganizationDir(vault), "org/hub"},
		{"WorkspaceMOCPath cascade", WorkspaceMOCPath(vault), "org/hub/moc-workspace-work.md"},
		{"CareerDir", CareerDir(vault), "growth/track"},
		{"EvaluationsDir cascade", EvaluationsDir(vault), "growth/track/evaluations"},
		{"WeeklySummaryPath cascade", WeeklySummaryPath(vault, 2027), "growth/track/weekly-summary-2027.md"},
		{"MeetingsDir", MeetingsDir(vault), "logs/calls"},
		{"GuidesDir", GuidesDir(vault), "meta/playbooks"},
		{"EvolutionLogPath cascade", EvolutionLogPath(vault), "meta/playbooks/agent-evolution.md"},
		{"LearningsGuidePath cascade", LearningsGuidePath(vault), "meta/playbooks/agent-learnings.md"},
		{"MetricsDashboardPath", MetricsDashboardPath(vault), "dashboards/main.md"},
		{"MasterMOCPath", MasterMOCPath(vault), "index.md"},
	}
	for _, tc := range checks {
		t.Run(tc.name, func(t *testing.T) {
			if tc.got != tc.want {
				t.Errorf("got %q, want %q", tc.got, tc.want)
			}
		})
	}

	allPeople := AllPeopleDirs(vault)
	if len(allPeople) != 2 || filepath.Base(allPeople[0]) != "members" {
		t.Errorf("AllPeopleDirs = %v, want configured team/members first", allPeople)
	}
	allMeetings := AllMeetingsDirs(vault)
	if len(allMeetings) != 1 || filepath.Base(allMeetings[0]) != "calls" {
		t.Errorf("AllMeetingsDirs = %v, want configured logs/calls", allMeetings)
	}
	if !IsPeoplePathForVault(vault, "team/members/ada.md") {
		t.Error("expected IsPeoplePathForVault to match configured people directory")
	}
	if IsPeoplePathForVault(vault, "other/ada.md") {
		t.Error("unexpected IsPeoplePathForVault match for unrelated directory")
	}
}

func TestPathResolvers_ExplicitWeeklyTemplateAndUnsafePathRejected(t *testing.T) {
	vault := t.TempDir()
	cfgYAML := `vault:
  paths:
    weekly_summary: "./journals/weekly-{{year}}.md"
    people: "../escape"
    systems: "/etc/passwd"
    guides: "meta/../../evil"
    evolution_log: "  "
`
	if err := os.WriteFile(filepath.Join(vault, ".daneel.yaml"), []byte(cfgYAML), 0600); err != nil {
		t.Fatal(err)
	}

	if got := WeeklySummaryPath(vault, 2028); got != "journals/weekly-2028.md" {
		t.Errorf("WeeklySummaryPath(2028) = %q, want journals/weekly-2028.md", got)
	}
	if got := PeopleDir(vault); got != "notes/people" {
		t.Errorf("unsafe people override should fall back, got %q", got)
	}
	if got := SystemsDir(vault); got != "notes/systems" {
		t.Errorf("absolute systems override should fall back, got %q", got)
	}
	if got := GuidesDir(vault); got != "meta/guides" {
		t.Errorf("traversal guides override should fall back, got %q", got)
	}
	if got := EvolutionLogPath(vault); got != "meta/guides/agent-evolution.md" {
		t.Errorf("blank evolution_log override should fall back, got %q", got)
	}
}

func TestPathResolvers_GlobalConfigOnlyAppliesToMatchingVault(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)

	targetVault := t.TempDir()
	otherVault := t.TempDir()

	cfgDir := filepath.Join(xdg, "daneel")
	if err := os.MkdirAll(cfgDir, 0750); err != nil {
		t.Fatal(err)
	}
	globalYAML := "vault_path: " + targetVault + "\nvault:\n  paths:\n    people: \"custom/people\"\n"
	if err := os.WriteFile(filepath.Join(cfgDir, "config.yaml"), []byte(globalYAML), 0600); err != nil {
		t.Fatal(err)
	}

	if got := PeopleDir(targetVault); got != "custom/people" {
		t.Errorf("matching global vault = %q, want custom/people", got)
	}
	if got := PeopleDir(otherVault); got != "notes/people" {
		t.Errorf("non-matching global vault leaked override: got %q, want notes/people", got)
	}
}

func TestPathResolvers_RootDirsAndTuiBridge(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	t.Setenv("DANEEL_TUI_BRIDGE_ADDR", "")

	fresh := t.TempDir()
	if got := DailyDir(fresh); got != "daily" {
		t.Errorf("DailyDir = %q, want daily", got)
	}
	if got := InboxDir(fresh); got != "inbox" {
		t.Errorf("InboxDir = %q, want inbox", got)
	}
	if got := SessionsDir(fresh); got != "inbox/sessions" {
		t.Errorf("SessionsDir = %q, want inbox/sessions", got)
	}
	if got := SourcesDir(fresh); got != "sources" {
		t.Errorf("SourcesDir = %q, want sources", got)
	}
	if got := SkillsDir(fresh); got != ".agents/skills" {
		t.Errorf("SkillsDir = %q, want .agents/skills", got)
	}
	if got := SkillProposalsDir(fresh); got != ".agents/skills/proposals" {
		t.Errorf("SkillProposalsDir = %q, want .agents/skills/proposals", got)
	}
	if got := ResolveTuiBridgeAddr(fresh); got != DefaultTuiBridgeAddr {
		t.Errorf("ResolveTuiBridgeAddr = %q, want %q", got, DefaultTuiBridgeAddr)
	}

	// Legacy propostas fallback
	legacy := t.TempDir()
	if err := os.MkdirAll(filepath.Join(legacy, ".agents", "skills", "propostas"), 0750); err != nil {
		t.Fatal(err)
	}
	if got := SkillProposalsDir(legacy); got != ".agents/skills/propostas" {
		t.Errorf("SkillProposalsDir legacy = %q, want .agents/skills/propostas", got)
	}

	// Explicit overrides & parent cascades
	custom := t.TempDir()
	cfgYAML := `vault:
  paths:
    daily: "journals"
    inbox: "capture"
    sources: "external"
    skills: ".daneel/skills"
tui:
  bridge_addr: "127.0.0.1:45555"
`
	if err := os.WriteFile(filepath.Join(custom, ".daneel.yaml"), []byte(cfgYAML), 0600); err != nil {
		t.Fatal(err)
	}
	if got := DailyDir(custom); got != "journals" {
		t.Errorf("DailyDir custom = %q, want journals", got)
	}
	if got := InboxDir(custom); got != "capture" {
		t.Errorf("InboxDir custom = %q, want capture", got)
	}
	if got := SessionsDir(custom); got != "capture/sessions" {
		t.Errorf("SessionsDir cascade = %q, want capture/sessions", got)
	}
	if got := SourcesDir(custom); got != "external" {
		t.Errorf("SourcesDir custom = %q, want external", got)
	}
	if got := MeetingsDir(custom); got != "external/meetings" {
		t.Errorf("MeetingsDir cascade = %q, want external/meetings", got)
	}
	if got := SkillsDir(custom); got != ".daneel/skills" {
		t.Errorf("SkillsDir custom = %q, want .daneel/skills", got)
	}
	if got := SkillProposalsDir(custom); got != ".daneel/skills/proposals" {
		t.Errorf("SkillProposalsDir cascade = %q, want .daneel/skills/proposals", got)
	}
	if got := ResolveTuiBridgeAddr(custom); got != "127.0.0.1:45555" {
		t.Errorf("ResolveTuiBridgeAddr custom = %q, want 127.0.0.1:45555", got)
	}

	// Config method + env override precedence
	cfg := &Config{Tui: TuiConfig{BridgeAddr: "127.0.0.1:46666"}}
	if got := cfg.GetTuiBridgeAddr(); got != "127.0.0.1:46666" {
		t.Errorf("GetTuiBridgeAddr = %q, want 127.0.0.1:46666", got)
	}
	t.Setenv("DANEEL_TUI_BRIDGE_ADDR", "127.0.0.1:47777")
	if got := cfg.GetTuiBridgeAddr(); got != "127.0.0.1:47777" {
		t.Errorf("GetTuiBridgeAddr env = %q, want 127.0.0.1:47777", got)
	}
	if got := ResolveTuiBridgeAddr(custom); got != "127.0.0.1:47777" {
		t.Errorf("ResolveTuiBridgeAddr env = %q, want 127.0.0.1:47777", got)
	}
}
