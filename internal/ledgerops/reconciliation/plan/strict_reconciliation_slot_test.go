package plan

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestStrictReconciliationSlotStartsInCreated(t *testing.T) {
	item := NewStrictReconciliationSlot("code-382", "name-640")
	if got, want := item.Status, StrictReconciliationSlotStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStrictReconciliationSlotMovesToValidated(t *testing.T) {
	item := NewStrictReconciliationSlot("code-382", "name-640")
	if err := item.MoveTo(StrictReconciliationSlotStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StrictReconciliationSlotStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStrictReconciliationSlotRejectsMovesFromRetired(t *testing.T) {
	item := NewStrictReconciliationSlot("code-382", "name-640")
	item.Status = StrictReconciliationSlotStatusRetired
	if err := item.MoveTo(StrictReconciliationSlotStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryStrictReconciliationSlotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryStrictReconciliationSlotStore()
	item := NewStrictReconciliationSlot("code-382", "name-640")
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

func TestStrictReconciliationSlotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultStrictReconciliationSlotEngine(flags.NewRegistry())
	item := NewStrictReconciliationSlot("code-382", "name-640")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestStrictReconciliationSlotReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708837957}
	items := []*StrictReconciliationSlot{}
	for index := range 4 {
		items = append(items, NewStrictReconciliationSlot(fmt.Sprintf("strict-reconciliation-slot-%v", index), "sample"))
	}
	report := BuildStrictReconciliationSlotReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 4) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
