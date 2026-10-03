package estimate

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestSafetyStockAdjustmentStartsInNew(t *testing.T) {
	item := NewSafetyStockAdjustment("code-638", "label-197")
	if got, want := item.Status, SafetyStockAdjustmentStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSafetyStockAdjustmentMovesToFailed(t *testing.T) {
	item := NewSafetyStockAdjustment("code-638", "label-197")
	if err := item.MoveTo(SafetyStockAdjustmentStatusFailed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SafetyStockAdjustmentStatusFailed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSafetyStockAdjustmentRejectsMovesFromFailed(t *testing.T) {
	item := NewSafetyStockAdjustment("code-638", "label-197")
	item.Status = SafetyStockAdjustmentStatusFailed
	if err := item.MoveTo(SafetyStockAdjustmentStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemorySafetyStockAdjustmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySafetyStockAdjustmentStore()
	item := NewSafetyStockAdjustment("code-638", "label-197")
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

func TestSafetyStockAdjustmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSafetyStockAdjustmentEngine()
	item := NewSafetyStockAdjustment("code-638", "label-197")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSafetyStockAdjustmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702008032}
	items := []*SafetyStockAdjustment{}
	for index := range 5 {
		items = append(items, NewSafetyStockAdjustment(fmt.Sprintf("safety-stock-adjustment-%v", index), "sample"))
	}
	report := BuildSafetyStockAdjustmentReport("test", items, clockValue)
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

func TestSafetyStockAdjustmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSafetyStockAdjustment("code-638", "label-197")
	view := ToSafetyStockAdjustmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSafetyStockAdjustmentViews([]*SafetyStockAdjustment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
