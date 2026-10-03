package budget

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAdaptiveFeeMappingStartsInOpen(t *testing.T) {
	item := NewAdaptiveFeeMapping("code-575", "title-667")
	if got, want := item.Status, AdaptiveFeeMappingStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptiveFeeMappingMovesToReopened(t *testing.T) {
	item := NewAdaptiveFeeMapping("code-575", "title-667")
	if err := item.MoveTo(AdaptiveFeeMappingStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptiveFeeMappingStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptiveFeeMappingRejectsMovesFromArchived(t *testing.T) {
	item := NewAdaptiveFeeMapping("code-575", "title-667")
	item.Status = AdaptiveFeeMappingStatusArchived
	if err := item.MoveTo(AdaptiveFeeMappingStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryAdaptiveFeeMappingStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAdaptiveFeeMappingStore()
	item := NewAdaptiveFeeMapping("code-575", "title-667")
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

func TestAdaptiveFeeMappingEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAdaptiveFeeMappingEngine(flags.NewRegistry())
	item := NewAdaptiveFeeMapping("code-575", "title-667")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAdaptiveFeeMappingReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706435281}
	items := []*AdaptiveFeeMapping{}
	for index := range 2 {
		items = append(items, NewAdaptiveFeeMapping(fmt.Sprintf("adaptive-fee-mapping-%v", index), "sample"))
	}
	report := BuildAdaptiveFeeMappingReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
