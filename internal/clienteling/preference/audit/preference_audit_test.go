package audit

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPreferenceAuditStartsInOpen(t *testing.T) {
	item := NewPreferenceAudit("code-611", "name-718")
	if got, want := item.Status, PreferenceAuditStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPreferenceAuditMovesToInReview(t *testing.T) {
	item := NewPreferenceAudit("code-611", "name-718")
	if err := item.MoveTo(PreferenceAuditStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PreferenceAuditStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPreferenceAuditRejectsMovesFromArchived(t *testing.T) {
	item := NewPreferenceAudit("code-611", "name-718")
	item.Status = PreferenceAuditStatusArchived
	if err := item.MoveTo(PreferenceAuditStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryPreferenceAuditStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPreferenceAuditStore()
	item := NewPreferenceAudit("code-611", "name-718")
	store.Save(item)
	found, ok := store.Find(item.Code)
	if !ok {
		t.Fatal("unexpected empty result")
	}
	if got, want := found.Code, item.Code; got != want {
		t.Errorf("code: got %v, want %v", got, want)
	}
	if got, want := len(store.List()), 1; got != want {
		t.Errorf("count: got %v, want %v", got, want)
	}
}

func TestPreferenceAuditReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705109245}
	items := []*PreferenceAudit{}
	for index := range 3 {
		items = append(items, NewPreferenceAudit(fmt.Sprintf("preference-audit-%v", index), "sample"))
	}
	report := BuildPreferenceAuditReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 3) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
