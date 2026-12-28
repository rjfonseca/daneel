//nolint:revive,misspell // package comment not required, Portuguese test fixtures
package meetings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMeetingsProcessor(t *testing.T) {
	tempDir := t.TempDir()

	inboxDir := filepath.Join(tempDir, "inbox")
	sourcesDir := filepath.Join(tempDir, "sources", "reunioes")
	peopleDir := filepath.Join(tempDir, "meta", "pessoas")

	_ = os.MkdirAll(inboxDir, 0750)
	_ = os.MkdirAll(sourcesDir, 0750)
	_ = os.MkdirAll(peopleDir, 0750)

	// Create a person profile
	personFile := filepath.Join(peopleDir, "ada-lovelace.md")
	personContent := `---
type: person
---
# 👤 Ada Lovelace

**Cargo / Papel:** Staff Engineer
**Squad / Tribo:** Core Systems

## 🤝 Histórico de Interações
`
	_ = os.WriteFile(personFile, []byte(personContent), 0600)

	// Create test meeting note in inbox
	meetFile := filepath.Join(inboxDir, "Alinhamento de Arquitetura - 2026-08-15 - Anotações do Gemini.md")
	meetContent := `# Alinhamento de Arquitetura

convidados Ada Lovelace, Alan Turing

### **Resumo**
Discutimos a migração do Ingress para Gateway API no GKE e o rollout do cluster de staging.

### **Próximas etapas**
- Finalizar RFC de Gateway API
- Testar deploy no staging
`
	_ = os.WriteFile(meetFile, []byte(meetContent), 0600)

	proc := NewProcessor(tempDir)
	rep, err := proc.ProcessInbox(true)
	if err != nil {
		t.Fatalf("ProcessInbox failed: %v", err)
	}

	if rep.TotalProcessed != 1 {
		t.Errorf("expected 1 meeting processed, got %d", rep.TotalProcessed)
	}

	m := rep.Meetings[0]
	if m.Title != "Alinhamento de Arquitetura" {
		t.Errorf("expected title 'Alinhamento de Arquitetura', got '%s'", m.Title)
	}
	if m.Date != "2026-08-15" {
		t.Errorf("expected date '2026-08-15', got '%s'", m.Date)
	}
	if len(m.ActionItems) != 2 {
		t.Errorf("expected 2 action items, got %d", len(m.ActionItems))
	}

	// Verify person interaction was synced
	updatedPersonData, _ := os.ReadFile(personFile) //nolint:gosec // intentional
	if !strings.Contains(string(updatedPersonData), "2026-08-15") {
		t.Errorf("expected person profile to contain interaction date 2026-08-15")
	}

	// Verify safefile backup was created for modified person profile
	backupDir := filepath.Join(tempDir, ".daneel", "backups")
	if _, err := os.Stat(backupDir); os.IsNotExist(err) {
		t.Errorf("expected safefile backup directory %s to exist after modifying person profile", backupDir)
	}

	// Verify original was cleaned from inbox
	if _, err := os.Stat(meetFile); !os.IsNotExist(err) {
		t.Errorf("expected original inbox file to be removed")
	}
}

func TestMeetingsProcessor_DeduplicatesActionsFootersAndFiltersInvalidParticipants(t *testing.T) {
	tempDir := t.TempDir()
	inboxDir := filepath.Join(tempDir, "inbox")
	peopleDir := filepath.Join(tempDir, "notes", "pessoas")
	_ = os.MkdirAll(inboxDir, 0750)
	_ = os.MkdirAll(peopleDir, 0750)

	// Existing person profile indexed by email
	adaProfile := `---
type: person
email: ada.lovelace@example.com
---
# 👤 Ada Lovelace

## 🤝 Histórico de Interações
`
	_ = os.WriteFile(filepath.Join(peopleDir, "ada-lovelace.md"), []byte(adaProfile), 0600)

	meetFile := filepath.Join(inboxDir, "Platform Sync - 2026-12-23 - Anotações do Gemini.md")
	meetContent := `# Platform Sync

Participantes: [ada.lovelace@example.com](mailto:ada.lovelace@example.com), [Alan Turing](mailto:alan@example.com), Alan Turing, [eng-backend@acme.corp](mailto:eng-backend@acme.corp), [Squad Platform](mailto:squad-platform@acme.corp), [Room Alpha](mailto:c_123@resource.calendar.google.com), [Gemini Notetaker](mailto:bot@example.com)

### Resumo
Discutimos a arquitetura do novo pipeline de eventos.

Discutimos a arquitetura do novo pipeline de eventos.

Você deve conferir as informações das anotações do Gemini, porque elas podem conter erros.

### Próximas etapas sugeridas
- Finalizar RFC de mensageria
- Revisar alertas de SLO

### Action Items
- [ ] Finalizar RFC de mensageria
- Publicar guia de migração

Review Gemini notes for accuracy and double-check details.
`
	_ = os.WriteFile(meetFile, []byte(meetContent), 0600)

	proc := NewProcessor(tempDir)
	rep, err := proc.ProcessInbox(true)
	if err != nil {
		t.Fatalf("ProcessInbox failed: %v", err)
	}
	if rep.TotalProcessed != 1 {
		t.Fatalf("expected 1 meeting processed, got %d", rep.TotalProcessed)
	}

	m := rep.Meetings[0]
	if len(m.Participants) != 2 {
		t.Fatalf("expected exactly 2 valid deduplicated participants (Ada Lovelace, Alan Turing), got %d: %#v", len(m.Participants), m.Participants)
	}
	if m.Participants[0] != "Ada Lovelace" || m.Participants[1] != "Alan Turing" {
		t.Errorf("unexpected participants: %#v", m.Participants)
	}

	if len(m.ActionItems) != 3 {
		t.Fatalf("expected 3 deduplicated action items, got %d: %#v", len(m.ActionItems), m.ActionItems)
	}

	savedBytes, err := os.ReadFile(filepath.Join(tempDir, m.SavedPath))
	if err != nil {
		t.Fatalf("failed to read archived meeting: %v", err)
	}
	saved := string(savedBytes)
	if strings.Contains(strings.ToLower(saved), "anotações do gemini") || strings.Contains(strings.ToLower(saved), "review gemini notes") {
		t.Errorf("expected Gemini disclaimer footers stripped, got:\n%s", saved)
	}
	if !strings.Contains(saved, "[Ada Lovelace](../../notes/pessoas/ada-lovelace.md)") {
		t.Errorf("expected Ada resolved by email to profile link, got:\n%s", saved)
	}
	if count := strings.Count(saved, "Discutimos a arquitetura do novo pipeline de eventos."); count != 1 {
		t.Errorf("expected deduplicated summary paragraph, got %d occurrences:\n%s", count, saved)
	}
}
