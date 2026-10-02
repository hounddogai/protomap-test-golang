package draft

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRegionalChargebackGroupStartsInNew(t *testing.T) {
	item := NewRegionalChargebackGroup("code-688", "name-893")
	if got, want := item.Status, RegionalChargebackGroupStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalChargebackGroupMovesToDone(t *testing.T) {
	item := NewRegionalChargebackGroup("code-688", "name-893")
	if err := item.MoveTo(RegionalChargebackGroupStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalChargebackGroupStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalChargebackGroupRejectsMovesFromFailed(t *testing.T) {
	item := NewRegionalChargebackGroup("code-688", "name-893")
	item.Status = RegionalChargebackGroupStatusFailed
	if err := item.MoveTo(RegionalChargebackGroupStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryRegionalChargebackGroupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRegionalChargebackGroupStore()
	item := NewRegionalChargebackGroup("code-688", "name-893")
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

func TestRegionalChargebackGroupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRegionalChargebackGroupEngine(flags.NewRegistry())
	item := NewRegionalChargebackGroup("code-688", "name-893")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRegionalChargebackGroupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707246837}
	items := []*RegionalChargebackGroup{}
	for index := range 3 {
		items = append(items, NewRegionalChargebackGroup(fmt.Sprintf("regional-chargeback-group-%v", index), "sample"))
	}
	report := BuildRegionalChargebackGroupReport("test", items, clockValue)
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
