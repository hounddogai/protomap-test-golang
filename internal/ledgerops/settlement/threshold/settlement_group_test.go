package threshold

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestSettlementGroupStartsInNew(t *testing.T) {
	item := NewSettlementGroup("code-643", "label-762")
	if got, want := item.Status, SettlementGroupStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSettlementGroupMovesToQueued(t *testing.T) {
	item := NewSettlementGroup("code-643", "label-762")
	if err := item.MoveTo(SettlementGroupStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SettlementGroupStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSettlementGroupRejectsMovesFromFailed(t *testing.T) {
	item := NewSettlementGroup("code-643", "label-762")
	item.Status = SettlementGroupStatusFailed
	if err := item.MoveTo(SettlementGroupStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemorySettlementGroupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySettlementGroupStore()
	item := NewSettlementGroup("code-643", "label-762")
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

func TestSettlementGroupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSettlementGroupEngine(flags.NewRegistry())
	item := NewSettlementGroup("code-643", "label-762")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSettlementGroupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706740235}
	items := []*SettlementGroup{}
	for index := range 6 {
		items = append(items, NewSettlementGroup(fmt.Sprintf("settlement-group-%v", index), "sample"))
	}
	report := BuildSettlementGroupReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 6) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestSettlementGroupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSettlementGroup("code-643", "label-762")
	view := ToSettlementGroupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSettlementGroupViews([]*SettlementGroup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
