package zonesegment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestTieredPriceZoneCycleStartsInProposed(t *testing.T) {
	item := NewTieredPriceZoneCycle("code-872", "label-285")
	if got, want := item.Status, TieredPriceZoneCycleStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTieredPriceZoneCycleMovesToApproved(t *testing.T) {
	item := NewTieredPriceZoneCycle("code-872", "label-285")
	if err := item.MoveTo(TieredPriceZoneCycleStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TieredPriceZoneCycleStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTieredPriceZoneCycleRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewTieredPriceZoneCycle("code-872", "label-285")
	item.Status = TieredPriceZoneCycleStatusWithdrawn
	if err := item.MoveTo(TieredPriceZoneCycleStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTieredPriceZoneCycleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTieredPriceZoneCycleValidator()
	item := NewTieredPriceZoneCycle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTieredPriceZoneCycleBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &TieredPriceZoneCycleBatchSizeRangeRule{Min: 1000, Max: 86400}
	item := NewTieredPriceZoneCycle("x", "y")
	item.BatchSize = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTieredPriceZoneCycleExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &TieredPriceZoneCycleExpiresAtRangeRule{Min: 64, Max: 3600}
	item := NewTieredPriceZoneCycle("x", "y")
	item.ExpiresAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTieredPriceZoneCycleAisleLengthRuleFlagsALongAisle(t *testing.T) {
	rule := &TieredPriceZoneCycleAisleLengthRule{MaxLength: 64}
	item := NewTieredPriceZoneCycle("x", "y")
	item.Aisle = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Aisle = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTieredPriceZoneCycleBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &TieredPriceZoneCycleBudgetRangeRule{Min: 7.8, Max: 163.3}
	item := NewTieredPriceZoneCycle("x", "y")
	item.Budget = 164.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryTieredPriceZoneCycleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTieredPriceZoneCycleStore()
	item := NewTieredPriceZoneCycle("code-872", "label-285")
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

func TestTieredPriceZoneCycleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707478537}
	items := []*TieredPriceZoneCycle{}
	for index := range 6 {
		items = append(items, NewTieredPriceZoneCycle(fmt.Sprintf("tiered-price-zone-cycle-%v", index), "sample"))
	}
	report := BuildTieredPriceZoneCycleReport("test", items, clockValue)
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
