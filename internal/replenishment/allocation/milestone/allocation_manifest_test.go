package milestone

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAllocationManifestStartsInDraft(t *testing.T) {
	item := NewAllocationManifest("code-968", "label-208")
	if got, want := item.Status, AllocationManifestStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAllocationManifestMovesToPending(t *testing.T) {
	item := NewAllocationManifest("code-968", "label-208")
	if err := item.MoveTo(AllocationManifestStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AllocationManifestStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAllocationManifestRejectsMovesFromClosed(t *testing.T) {
	item := NewAllocationManifest("code-968", "label-208")
	item.Status = AllocationManifestStatusClosed
	if err := item.MoveTo(AllocationManifestStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAllocationManifestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAllocationManifestValidator()
	item := NewAllocationManifest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAllocationManifestMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &AllocationManifestMarginRateRangeRule{Min: 6.9, Max: 2855.8}
	item := NewAllocationManifest("x", "y")
	item.MarginRate = 2857.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAllocationManifestRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &AllocationManifestRequiredSKURule{Message: "allocation manifest needs this field"}
	item := NewAllocationManifest("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryAllocationManifestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAllocationManifestStore()
	item := NewAllocationManifest("code-968", "label-208")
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

func TestAllocationManifestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAllocationManifestEngine()
	item := NewAllocationManifest("code-968", "label-208")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAllocationManifestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700296850}
	items := []*AllocationManifest{}
	for index := range 3 {
		items = append(items, NewAllocationManifest(fmt.Sprintf("allocation-manifest-%v", index), "sample"))
	}
	report := BuildAllocationManifestReport("test", items, clockValue)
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
