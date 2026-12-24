//nolint:revive // package comment not required
package config

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

type vaultPathsFile struct {
	VaultPath string `yaml:"vault_path"`
	Vault     struct {
		Paths VaultPathsConfig `yaml:"paths"`
	} `yaml:"vault"`
	Tui struct {
		BridgeAddr string `yaml:"bridge_addr"`
	} `yaml:"tui"`
}

func loadVaultFile(vaultRoot string) vaultPathsFile {
	if vaultRoot == "" {
		return vaultPathsFile{}
	}
	localCfg := filepath.Join(vaultRoot, ".daneel.yaml")
	if data, err := os.ReadFile(localCfg); err == nil { //nolint:gosec // intentional vault config path
		var parsed vaultPathsFile
		if err := yaml.Unmarshal(data, &parsed); err == nil {
			return parsed
		}
		return vaultPathsFile{}
	}

	globalCfg := GlobalConfigFile()
	if data, err := os.ReadFile(globalCfg); err == nil { //nolint:gosec // intentional global config path
		var parsed vaultPathsFile
		if err := yaml.Unmarshal(data, &parsed); err == nil && parsed.VaultPath != "" {
			if filepath.Clean(expandHome(parsed.VaultPath)) == filepath.Clean(vaultRoot) {
				return parsed
			}
		}
	}
	return vaultPathsFile{}
}

func loadVaultPaths(vaultRoot string) VaultPathsConfig {
	return loadVaultFile(vaultRoot).Vault.Paths
}

// ResolveTuiBridgeAddr returns the resolved TUI bridge address for vaultRoot
// (DANEEL_TUI_BRIDGE_ADDR -> tui.bridge_addr -> DefaultTuiBridgeAddr).
func ResolveTuiBridgeAddr(vaultRoot string) string {
	if env := strings.TrimSpace(os.Getenv("DANEEL_TUI_BRIDGE_ADDR")); env != "" {
		return env
	}
	if addr := strings.TrimSpace(loadVaultFile(vaultRoot).Tui.BridgeAddr); addr != "" {
		return addr
	}
	if vaultRoot == "" {
		globalCfg := GlobalConfigFile()
		if data, err := os.ReadFile(globalCfg); err == nil { //nolint:gosec // intentional global config path
			var parsed vaultPathsFile
			if err := yaml.Unmarshal(data, &parsed); err == nil {
				if addr := strings.TrimSpace(parsed.Tui.BridgeAddr); addr != "" {
					return addr
				}
			}
		}
	}
	return DefaultTuiBridgeAddr
}

// sanitizeVaultRelPath normalizes a user-configured vault-relative path and rejects
// empty strings, absolute paths, and parent-directory ("..") traversal segments.
func sanitizeVaultRelPath(p string) string {
	s := strings.TrimSpace(p)
	if s == "" {
		return ""
	}
	if filepath.IsAbs(s) || strings.HasPrefix(s, "/") || strings.HasPrefix(s, `\`) {
		return ""
	}
	s = strings.ReplaceAll(s, `\`, "/")
	for _, seg := range strings.Split(s, "/") {
		if seg == ".." {
			return ""
		}
	}
	cleaned := strings.Trim(strings.TrimPrefix(path.Clean(s), "./"), "/")
	if cleaned == "" || cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return ""
	}
	return cleaned
}

// ResolveExistingOrCanonical returns the canonical English relative path if it exists on disk,
// otherwise the first legacy Portuguese relative path that exists on disk,
// otherwise the canonical English relative path (for fresh vaults).
func ResolveExistingOrCanonical(vaultRoot, canonicalRel string, legacyRels ...string) string {
	canon := filepath.ToSlash(canonicalRel)
	if vaultRoot == "" {
		return canon
	}
	if _, err := os.Stat(filepath.Join(vaultRoot, filepath.FromSlash(canon))); err == nil {
		return canon
	}
	for _, legacy := range legacyRels {
		leg := filepath.ToSlash(legacy)
		if _, err := os.Stat(filepath.Join(vaultRoot, filepath.FromSlash(leg))); err == nil {
			return leg
		}
	}
	return canon
}

// ResolveExistingDirs returns all existing absolute directories in priority order
// (canonical first, then legacy fallbacks), deduplicated.
func ResolveExistingDirs(vaultRoot, canonicalRel string, legacyRels ...string) []string {
	if vaultRoot == "" {
		return nil
	}
	candidates := make([]string, 0, 1+len(legacyRels))
	candidates = append(candidates, canonicalRel)
	candidates = append(candidates, legacyRels...)

	seen := make(map[string]bool, len(candidates))
	var out []string
	for _, rel := range candidates {
		abs := filepath.Clean(filepath.Join(vaultRoot, filepath.FromSlash(rel)))
		if seen[abs] {
			continue
		}
		if info, err := os.Stat(abs); err == nil && info.IsDir() {
			seen[abs] = true
			out = append(out, abs)
		}
	}
	return out
}

func pathExists(vaultRoot, rel string) bool {
	if vaultRoot == "" {
		return false
	}
	_, err := os.Stat(filepath.Join(vaultRoot, filepath.FromSlash(rel)))
	return err == nil
}

func resolveMOCWithParentOverride(vaultRoot, explicitOverride, parentOverride, defaultFileName, canonical, legacy, legacyParentDir, canonicalParentDir string) string {
	if o := sanitizeVaultRelPath(explicitOverride); o != "" {
		return o
	}
	if p := sanitizeVaultRelPath(parentOverride); p != "" {
		return path.Join(p, defaultFileName)
	}
	if vaultRoot == "" {
		return canonical
	}
	if pathExists(vaultRoot, canonical) {
		return canonical
	}
	if pathExists(vaultRoot, legacy) {
		return legacy
	}
	if pathExists(vaultRoot, legacyParentDir) && !pathExists(vaultRoot, canonicalParentDir) {
		return legacy
	}
	return canonical
}

// DailyDir returns the resolved relative path for daily log notes.
func DailyDir(vaultRoot string) string {
	if o := sanitizeVaultRelPath(loadVaultPaths(vaultRoot).Daily); o != "" {
		return o
	}
	return "daily"
}

// InboxDir returns the resolved relative path for inbox drafts.
func InboxDir(vaultRoot string) string {
	if o := sanitizeVaultRelPath(loadVaultPaths(vaultRoot).Inbox); o != "" {
		return o
	}
	return "inbox"
}

// SessionsDir returns the resolved relative path for compiled agent session notes.
func SessionsDir(vaultRoot string) string {
	vp := loadVaultPaths(vaultRoot)
	if o := sanitizeVaultRelPath(vp.Sessions); o != "" {
		return o
	}
	if p := sanitizeVaultRelPath(vp.Inbox); p != "" {
		return path.Join(p, "sessions")
	}
	return "inbox/sessions"
}

// SourcesDir returns the resolved relative path for harvested external source notes.
func SourcesDir(vaultRoot string) string {
	if o := sanitizeVaultRelPath(loadVaultPaths(vaultRoot).Sources); o != "" {
		return o
	}
	return "sources"
}

// SkillsDir returns the resolved relative path for agent skills.
func SkillsDir(vaultRoot string) string {
	if o := sanitizeVaultRelPath(loadVaultPaths(vaultRoot).Skills); o != "" {
		return o
	}
	return ".agents/skills"
}

// SkillProposalsDir returns the resolved relative path for mined skill proposals.
func SkillProposalsDir(vaultRoot string) string {
	vp := loadVaultPaths(vaultRoot)
	if o := sanitizeVaultRelPath(vp.SkillProposals); o != "" {
		return o
	}
	if p := sanitizeVaultRelPath(vp.Skills); p != "" {
		return path.Join(p, "proposals")
	}
	return ResolveExistingOrCanonical(vaultRoot, ".agents/skills/proposals", ".agents/skills/propostas")
}

// PeopleDir returns the resolved relative path for people profiles.
func PeopleDir(vaultRoot string) string {
	if o := sanitizeVaultRelPath(loadVaultPaths(vaultRoot).People); o != "" {
		return o
	}
	return ResolveExistingOrCanonical(vaultRoot, "notes/people", "notes/pessoas", "meta/pessoas")
}

// AllPeopleDirs returns all existing absolute people directories in priority order.
func AllPeopleDirs(vaultRoot string) []string {
	if o := sanitizeVaultRelPath(loadVaultPaths(vaultRoot).People); o != "" {
		return ResolveExistingDirs(vaultRoot, o, "notes/people", "notes/pessoas", "meta/pessoas")
	}
	return ResolveExistingDirs(vaultRoot, "notes/people", "notes/pessoas", "meta/pessoas")
}

// IsPeoplePath reports whether relPath belongs to a canonical or legacy people directory.
func IsPeoplePath(relPath string) bool {
	p := strings.TrimPrefix(filepath.ToSlash(relPath), "./")
	return strings.HasPrefix(p, "notes/people/") ||
		strings.HasPrefix(p, "notes/pessoas/") ||
		strings.HasPrefix(p, "meta/people/") ||
		strings.HasPrefix(p, "meta/pessoas/")
}

// IsPeoplePathForVault reports whether relPath belongs to a configured, canonical, or legacy people directory.
func IsPeoplePathForVault(vaultRoot, relPath string) bool {
	if IsPeoplePath(relPath) {
		return true
	}
	if o := sanitizeVaultRelPath(loadVaultPaths(vaultRoot).People); o != "" {
		p := strings.TrimPrefix(filepath.ToSlash(relPath), "./")
		return strings.HasPrefix(p, o+"/")
	}
	return false
}

// IsPeopleMOC reports whether filename matches the canonical or legacy people MOC.
func IsPeopleMOC(filename string) bool {
	base := strings.ToLower(filepath.Base(filename))
	return base == "moc-people.md" || base == "moc-pessoas.md"
}

// SystemsDir returns the resolved relative path for system notes.
func SystemsDir(vaultRoot string) string {
	if o := sanitizeVaultRelPath(loadVaultPaths(vaultRoot).Systems); o != "" {
		return o
	}
	return ResolveExistingOrCanonical(vaultRoot, "notes/systems", "notes/sistemas")
}

// SystemsMOCPath returns the resolved relative path for the systems Map of Content.
func SystemsMOCPath(vaultRoot string) string {
	vp := loadVaultPaths(vaultRoot)
	return resolveMOCWithParentOverride(
		vaultRoot,
		vp.SystemsMOC,
		vp.Systems,
		"moc-systems.md",
		"notes/systems/moc-systems.md",
		"notes/sistemas/moc-sistemas.md",
		"notes/sistemas",
		"notes/systems",
	)
}

// SynthesesDir returns the resolved relative path for Dream Cycle synthesis notes.
func SynthesesDir(vaultRoot string) string {
	if o := sanitizeVaultRelPath(loadVaultPaths(vaultRoot).Syntheses); o != "" {
		return o
	}
	return ResolveExistingOrCanonical(vaultRoot, "notes/syntheses", "notes/sinteses")
}

// ProcessesDir returns the resolved relative path for processes notes.
func ProcessesDir(vaultRoot string) string {
	if o := sanitizeVaultRelPath(loadVaultPaths(vaultRoot).Processes); o != "" {
		return o
	}
	return ResolveExistingOrCanonical(vaultRoot, "notes/processes", "notes/processos") //nolint:misspell // legacy Portuguese vault fallback
}

// ActiveTicketsMOCPath returns the resolved relative path for the active Jira tickets MOC.
func ActiveTicketsMOCPath(vaultRoot string) string {
	vp := loadVaultPaths(vaultRoot)
	return resolveMOCWithParentOverride(
		vaultRoot,
		vp.ActiveTicketsMOC,
		vp.Processes,
		"moc-active-tickets.md",
		"notes/processes/moc-active-tickets.md",
		"notes/processos/moc-tickets-ativos.md", //nolint:misspell // legacy Portuguese vault fallback
		"notes/processos",                       //nolint:misspell // legacy Portuguese vault fallback
		"notes/processes",
	)
}

// OrganizationDir returns the resolved relative path for organization notes.
func OrganizationDir(vaultRoot string) string {
	if o := sanitizeVaultRelPath(loadVaultPaths(vaultRoot).Organization); o != "" {
		return o
	}
	return ResolveExistingOrCanonical(vaultRoot, "notes/organization", "notes/organizacao")
}

// WorkspaceMOCPath returns the resolved relative path for the workspace repositories MOC.
func WorkspaceMOCPath(vaultRoot string) string {
	vp := loadVaultPaths(vaultRoot)
	return resolveMOCWithParentOverride(
		vaultRoot,
		vp.WorkspaceMOC,
		vp.Organization,
		"moc-workspace-work.md",
		"notes/organization/moc-workspace-work.md",
		"notes/organizacao/moc-workspace-work.md",
		"notes/organizacao",
		"notes/organization",
	)
}

// CareerDir returns the resolved relative path for career notes.
func CareerDir(vaultRoot string) string {
	if o := sanitizeVaultRelPath(loadVaultPaths(vaultRoot).Career); o != "" {
		return o
	}
	return ResolveExistingOrCanonical(vaultRoot, "notes/career", "notes/carreira", "meta/carreira")
}

// EvaluationsDir returns the resolved relative path for performance evaluations.
func EvaluationsDir(vaultRoot string) string {
	vp := loadVaultPaths(vaultRoot)
	return resolveMOCWithParentOverride(
		vaultRoot,
		vp.Evaluations,
		vp.Career,
		"evaluations",
		"notes/career/evaluations",
		"notes/carreira/avaliacoes",
		"notes/carreira",
		"notes/career",
	)
}

// WeeklySummaryPath returns the resolved relative path for the weekly summary / active backlog note.
func WeeklySummaryPath(vaultRoot string, year int) string {
	vp := loadVaultPaths(vaultRoot)
	if vp.WeeklySummary != "" {
		replaced := strings.ReplaceAll(vp.WeeklySummary, "{{year}}", strconv.Itoa(year))
		if o := sanitizeVaultRelPath(replaced); o != "" {
			return o
		}
	}
	if p := sanitizeVaultRelPath(vp.Career); p != "" {
		return path.Join(p, fmt.Sprintf("weekly-summary-%d.md", year))
	}

	canonical := fmt.Sprintf("notes/career/weekly-summary-%d.md", year)
	legacy := []string{
		"notes/career/weekly-summary.md",
		fmt.Sprintf("notes/carreira/sumario-semanal-atividades-impactos-%d.md", year), //nolint:misspell // legacy Portuguese vault fallback
		fmt.Sprintf("meta/carreira/sumario-semanal-atividades-impactos-%d.md", year),  //nolint:misspell // legacy Portuguese vault fallback
	}
	if year != 2026 {
		legacy = append(legacy,
			"notes/carreira/sumario-semanal-atividades-impactos-2026.md", //nolint:misspell // legacy Portuguese vault fallback
			"meta/carreira/sumario-semanal-atividades-impactos-2026.md",  //nolint:misspell // legacy Portuguese vault fallback
		)
	}
	return ResolveExistingOrCanonical(vaultRoot, canonical, legacy...)
}

// MeetingsDir returns the resolved relative path for archived meeting notes.
func MeetingsDir(vaultRoot string) string {
	vp := loadVaultPaths(vaultRoot)
	if o := sanitizeVaultRelPath(vp.Meetings); o != "" {
		return o
	}
	if s := sanitizeVaultRelPath(vp.Sources); s != "" {
		return path.Join(s, "meetings")
	}
	return ResolveExistingOrCanonical(vaultRoot, "sources/meetings", "sources/reunioes")
}

// AllMeetingsDirs returns all existing absolute meetings directories in priority order.
func AllMeetingsDirs(vaultRoot string) []string {
	vp := loadVaultPaths(vaultRoot)
	if o := sanitizeVaultRelPath(vp.Meetings); o != "" {
		return ResolveExistingDirs(vaultRoot, o, "sources/meetings", "sources/reunioes")
	}
	if s := sanitizeVaultRelPath(vp.Sources); s != "" {
		return ResolveExistingDirs(vaultRoot, path.Join(s, "meetings"), "sources/meetings", "sources/reunioes")
	}
	return ResolveExistingDirs(vaultRoot, "sources/meetings", "sources/reunioes")
}

// GuidesDir returns the resolved relative path for meta guides.
func GuidesDir(vaultRoot string) string {
	if o := sanitizeVaultRelPath(loadVaultPaths(vaultRoot).Guides); o != "" {
		return o
	}
	return ResolveExistingOrCanonical(vaultRoot, "meta/guides", "meta/guias")
}

// EvolutionLogPath returns the resolved relative path for the agent evolution log.
func EvolutionLogPath(vaultRoot string) string {
	vp := loadVaultPaths(vaultRoot)
	if o := sanitizeVaultRelPath(vp.EvolutionLog); o != "" {
		return o
	}
	if p := sanitizeVaultRelPath(vp.Guides); p != "" {
		return path.Join(p, "agent-evolution.md")
	}
	return ResolveExistingOrCanonical(vaultRoot, "meta/guides/agent-evolution.md", "meta/guias/agente-evolucao.md")
}

// LearningsGuidePath returns the resolved relative path for the agent learnings guide.
func LearningsGuidePath(vaultRoot string) string {
	vp := loadVaultPaths(vaultRoot)
	if o := sanitizeVaultRelPath(vp.LearningsGuide); o != "" {
		return o
	}
	if p := sanitizeVaultRelPath(vp.Guides); p != "" {
		return path.Join(p, "agent-learnings.md")
	}
	return ResolveExistingOrCanonical(vaultRoot, "meta/guides/agent-learnings.md", "meta/guias/aprendizados-agente.md")
}

// MetricsDashboardPath returns the resolved relative path for the metrics dashboard.
func MetricsDashboardPath(vaultRoot string) string {
	if o := sanitizeVaultRelPath(loadVaultPaths(vaultRoot).MetricsDashboard); o != "" {
		return o
	}
	return ResolveExistingOrCanonical(vaultRoot, "meta/metrics-dashboard.md", "meta/dashboard-metricas.md")
}

// MasterMOCPath returns the resolved relative path for the master vault index MOC.
func MasterMOCPath(vaultRoot string) string {
	if o := sanitizeVaultRelPath(loadVaultPaths(vaultRoot).MasterMOC); o != "" {
		return o
	}
	return ResolveExistingOrCanonical(vaultRoot, "notes/moc-master-index.md", "notes/moc-indice-geral.md")
}

var archetypeAliasMap = map[string][]string{
	"A_Strategic":    {"A_Estrategico"},
	"A_Estrategico":  {"A_Strategic"},
	"B_LocalImpact":  {"B_ImpactoLocal"},
	"B_ImpactoLocal": {"B_LocalImpact"},
	"C_GlueWork":     {},
	"D_LowImpact":    {},
	"E_Overhead":     {},
}

// ShortArchetypeCode returns the leading single-letter/prefix code of an archetype ID (e.g. "A_Strategic" -> "A").
func ShortArchetypeCode(archID string) string {
	if idx := strings.IndexByte(archID, '_'); idx > 0 {
		return archID[:idx]
	}
	return archID
}

// ArchetypeAliases returns legacy/canonical alternate IDs and the short code for an archetype ID.
func ArchetypeAliases(archID string) []string {
	var aliases []string
	seen := map[string]bool{archID: true}
	for _, a := range archetypeAliasMap[archID] {
		if a != "" && !seen[a] {
			seen[a] = true
			aliases = append(aliases, a)
		}
	}
	if sc := ShortArchetypeCode(archID); sc != "" && !seen[sc] {
		aliases = append(aliases, sc)
	}
	return aliases
}

// LookupArchetypeHours extracts numeric hours for archID from YAML frontmatter,
// checking canonical `time-<id>`, legacy `tempo-<id>`, raw `<id>`, plus aliases and short codes.
func LookupArchetypeHours(rawFM map[string]interface{}, archID string) float64 {
	if rawFM == nil {
		return 0
	}
	ids := append([]string{archID}, ArchetypeAliases(archID)...)
	for _, id := range ids {
		for _, key := range []string{"time-" + id, "tempo-" + id, id} {
			if v, ok := rawFM[key]; ok {
				if f := anyToFloat(v); f != 0 {
					return f
				}
			}
		}
	}
	return 0
}

// LookupArchetypeMetric looks up a metric value by archetype ID, then aliases, then short code.
func LookupArchetypeMetric(m map[string]float64, archID string) float64 {
	if m == nil {
		return 0
	}
	if v, ok := m[archID]; ok {
		return v
	}
	for _, alias := range ArchetypeAliases(archID) {
		if v, ok := m[alias]; ok {
			return v
		}
	}
	return 0
}

func anyToFloat(v interface{}) float64 {
	if v == nil {
		return 0
	}
	switch val := v.(type) {
	case float64:
		return val
	case float32:
		return float64(val)
	case int:
		return float64(val)
	case int64:
		return float64(val)
	case string:
		f, _ := strconv.ParseFloat(strings.TrimSpace(val), 64)
		return f
	}
	return 0
}
