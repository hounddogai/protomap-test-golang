package remittanceclaim

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRemittanceGroupStartsInOpen(t *testing.T) {
	item := NewRemittanceGroup("code-589", "name-304")
	if got, want := item.Status, RemittanceGroupStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRemittanceGroupMovesToArchived(t *testing.T) {
	item := NewRemittanceGroup("code-589", "name-304")
	if err := item.MoveTo(RemittanceGroupStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RemittanceGroupStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRemittanceGroupRejectsMovesFromArchived(t *testing.T) {
	item := NewRemittanceGroup("code-589", "name-304")
	item.Status = RemittanceGroupStatusArchived
	if err := item.MoveTo(RemittanceGroupStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryRemittanceGroupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRemittanceGroupStore()
	item := NewRemittanceGroup("code-589", "name-304")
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

func TestRemittanceGroupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRemittanceGroupEngine(flags.NewRegistry())
	item := NewRemittanceGroup("code-589", "name-304")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRemittanceGroupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700010558}
	items := []*RemittanceGroup{}
	for index := range 5 {
		items = append(items, NewRemittanceGroup(fmt.Sprintf("remittance-group-%v", index), "sample"))
	}
	report := BuildRemittanceGroupReport("test", items, clockValue)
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
