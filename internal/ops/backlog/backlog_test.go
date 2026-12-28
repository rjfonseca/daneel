//nolint:revive // package comment not required
package backlog

import (
	"os"
	"path/filepath"
	"testing"
)

func TestActiveBacklog(t *testing.T) {
	tempDir := t.TempDir()

	careerDir := filepath.Join(tempDir, "notes", "career")
	_ = os.MkdirAll(careerDir, 0750)

	summaryFile := filepath.Join(careerDir, "weekly-summary-2026.md")
	content := `# Weekly Summary

## 📌 Current Focus & Active Backlog

### 🔴 P0 - Urgent
- [ ] **Gateway API Rollout:** Complete cutover to 100% of traffic.
- [x] **Ingress Fix:** Completed successfully.

### 🟡 P1 - Strategic
- [ ] **Agent Research:** Benchmark open-source orchestration tools.

## 📅 Weekly History
Previous history...
`
	_ = os.WriteFile(summaryFile, []byte(content), 0600)

	rep, err := GetActiveBacklog(tempDir)
	if err != nil {
		t.Fatalf("GetActiveBacklog failed: %v", err)
	}

	if len(rep.Items) != 3 {
		t.Fatalf("expected 3 backlog items, got %d", len(rep.Items))
	}

	if rep.Items[0].Priority != "P0" || rep.Items[0].Completed != false {
		t.Errorf("unexpected item 0: %+v", rep.Items[0])
	}
	if rep.Items[1].Priority != "P0" || rep.Items[1].Completed != true {
		t.Errorf("unexpected item 1: %+v", rep.Items[1])
	}
	if rep.Items[2].Priority != "P1" || rep.Items[2].Completed != false {
		t.Errorf("unexpected item 2: %+v", rep.Items[2])
	}
}
