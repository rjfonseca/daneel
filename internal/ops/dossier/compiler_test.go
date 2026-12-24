//nolint:revive // package comment not required
package dossier

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAVDCompiler(t *testing.T) {
	tempDir := t.TempDir()

	dailyDir := filepath.Join(tempDir, "daily")
	careerDir := filepath.Join(tempDir, "notes", "career")
	peopleDir := filepath.Join(tempDir, "notes", "people")
	evalsDir := filepath.Join(tempDir, "notes", "career", "evaluations")

	_ = os.MkdirAll(dailyDir, 0750)
	_ = os.MkdirAll(careerDir, 0750)
	_ = os.MkdirAll(peopleDir, 0750)
	_ = os.MkdirAll(evalsDir, 0750)

	// Create a daily note with frontmatter telemetry
	dailyFile := filepath.Join(dailyDir, "2026-08-10.md")
	dailyContent := `---
type: daily
time-A_Strategic: 3.5
time-B_LocalImpact: 2.0
time-C_GlueWork: 1.5
time-E_Overhead: 0.5
---
# 2026-08-10

- [A] Worked on Daneel Architecture RFC.
- [B] Fixed rate limiting bug.
- [C] 1:1 with [[alan-turing]].
`
	_ = os.WriteFile(dailyFile, []byte(dailyContent), 0600)

	// Create individual goal
	metaFile := filepath.Join(careerDir, "goal-2026-platform.md")
	metaContent := `---
type: career
description: Build the Autonomous Agents Platform
---
# Goal 2026: Autonomous Agents Platform
`
	_ = os.WriteFile(metaFile, []byte(metaContent), 0600)

	// Create person profile
	personFile := filepath.Join(peopleDir, "alan-turing.md")
	personContent := `---
type: person
---
# 👤 Alan Turing

**Role:** Staff Engineer
**Squad / Team:** Platform

## 🤝 Interactions
- **2026-08-10** - Technical architecture alignment.
- **2026-07-15** - Mentorship and PRD review.
`
	_ = os.WriteFile(personFile, []byte(personContent), 0600)

	comp := NewCompiler(tempDir)

	outPath := filepath.Join(evalsDir, "dossier-test.md")
	dossier, err := comp.Compile(2026, 0, outPath)
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}

	if dossier.Telemetry.TotalHours != 7.5 {
		t.Errorf("expected 7.5 total hours, got %.1f", dossier.Telemetry.TotalHours)
	}
	if len(dossier.Metas) != 1 {
		t.Errorf("expected 1 meta, got %d", len(dossier.Metas))
	}
	if len(dossier.PeopleImpacted) != 1 {
		t.Errorf("expected 1 person impacted, got %d", len(dossier.PeopleImpacted))
	}
	if dossier.PeopleImpacted[0].InteractionsCount != 2 {
		t.Errorf("expected 2 interactions, got %d", dossier.PeopleImpacted[0].InteractionsCount)
	}

	if _, err := os.Stat(outPath); os.IsNotExist(err) {
		t.Errorf("dossier output file was not created: %s", outPath)
	}
}
