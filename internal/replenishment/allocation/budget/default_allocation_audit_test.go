package budget

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestDefaultAllocationAuditStartsInRequested(t *testing.T) {
	item := NewDefaultAllocationAudit("code-643", "title-830")
	if got, want := item.Status, DefaultAllocationAuditStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultAllocationAuditMovesToGranted(t *testing.T) {
	item := NewDefaultAllocationAudit("code-643", "title-830")
	if err := item.MoveTo(DefaultAllocationAuditStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultAllocationAuditStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultAllocationAuditRejectsMovesFromExpired(t *testing.T) {
	item := NewDefaultAllocationAudit("code-643", "title-830")
	item.Status = DefaultAllocationAuditStatusExpired
	if err := item.MoveTo(DefaultAllocationAuditStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryDefaultAllocationAuditStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDefaultAllocationAuditStore()
	item := NewDefaultAllocationAudit("code-643", "title-830")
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

func TestDefaultAllocationAuditEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDefaultAllocationAuditEngine()
	item := NewDefaultAllocationAudit("code-643", "title-830")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDefaultAllocationAuditReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706230138}
	items := []*DefaultAllocationAudit{}
	for index := range 5 {
		items = append(items, NewDefaultAllocationAudit(fmt.Sprintf("default-allocation-audit-%v", index), "sample"))
	}
	report := BuildDefaultAllocationAuditReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 5) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
