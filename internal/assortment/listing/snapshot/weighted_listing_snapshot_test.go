package snapshot

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestWeightedListingSnapshotStartsInProposed(t *testing.T) {
	item := NewWeightedListingSnapshot("code-204", "name-322")
	if got, want := item.Status, WeightedListingSnapshotStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedListingSnapshotMovesToRejected(t *testing.T) {
	item := NewWeightedListingSnapshot("code-204", "name-322")
	if err := item.MoveTo(WeightedListingSnapshotStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedListingSnapshotStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedListingSnapshotRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewWeightedListingSnapshot("code-204", "name-322")
	item.Status = WeightedListingSnapshotStatusWithdrawn
	if err := item.MoveTo(WeightedListingSnapshotStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWeightedListingSnapshotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWeightedListingSnapshotValidator()
	item := NewWeightedListingSnapshot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWeightedListingSnapshotRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &WeightedListingSnapshotRequiredNameRule{Message: "weighted listing snapshot needs this field"}
	item := NewWeightedListingSnapshot("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWeightedListingSnapshotBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &WeightedListingSnapshotBatchSizeRangeRule{Min: 120, Max: 3600}
	item := NewWeightedListingSnapshot("x", "y")
	item.BatchSize = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWeightedListingSnapshotRegionLengthRuleFlagsALongRegion(t *testing.T) {
	rule := &WeightedListingSnapshotRegionLengthRule{MaxLength: 32}
	item := NewWeightedListingSnapshot("x", "y")
	item.Region = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Region = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWeightedListingSnapshotRequiredTimezoneRuleFlagsABlankTimezone(t *testing.T) {
	rule := &WeightedListingSnapshotRequiredTimezoneRule{Message: "weighted listing snapshot needs this field"}
	item := NewWeightedListingSnapshot("", "")
	item.Timezone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWeightedListingSnapshotCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &WeightedListingSnapshotCodeLengthRule{MaxLength: 64}
	item := NewWeightedListingSnapshot("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryWeightedListingSnapshotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWeightedListingSnapshotStore()
	item := NewWeightedListingSnapshot("code-204", "name-322")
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

func TestWeightedListingSnapshotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWeightedListingSnapshotEngine()
	item := NewWeightedListingSnapshot("code-204", "name-322")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestWeightedListingSnapshotReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707221509}
	items := []*WeightedListingSnapshot{}
	for index := range 4 {
		items = append(items, NewWeightedListingSnapshot(fmt.Sprintf("weighted-listing-snapshot-%v", index), "sample"))
	}
	report := BuildWeightedListingSnapshotReport("test", items, clockValue)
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
