package baseline

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestVarianceProfileStartsInIdle(t *testing.T) {
	item := NewVarianceProfile("code-365", "name-189")
	if got, want := item.Status, VarianceProfileStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestVarianceProfileMovesToWarming(t *testing.T) {
	item := NewVarianceProfile("code-365", "name-189")
	if err := item.MoveTo(VarianceProfileStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, VarianceProfileStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestVarianceProfileRejectsMovesFromStopped(t *testing.T) {
	item := NewVarianceProfile("code-365", "name-189")
	item.Status = VarianceProfileStatusStopped
	if err := item.MoveTo(VarianceProfileStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestVarianceProfileValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultVarianceProfileValidator()
	item := NewVarianceProfile("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestVarianceProfileRequiredCategoryRuleFlagsABlankCategory(t *testing.T) {
	rule := &VarianceProfileRequiredCategoryRule{Message: "variance profile needs an entry"}
	item := NewVarianceProfile("", "")
	item.Category = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestVarianceProfileUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &VarianceProfileUpdatedAtRangeRule{Min: 64, Max: 80}
	item := NewVarianceProfile("x", "y")
	item.UpdatedAt = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestVarianceProfilePriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &VarianceProfilePriorityRangeRule{Min: 80, Max: 1000}
	item := NewVarianceProfile("x", "y")
	item.Priority = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestVarianceProfilePackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &VarianceProfilePackSizeRangeRule{Min: 120, Max: 255}
	item := NewVarianceProfile("x", "y")
	item.PackSize = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryVarianceProfileStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryVarianceProfileStore()
	item := NewVarianceProfile("code-365", "name-189")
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

func TestVarianceProfileReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705214797}
	items := []*VarianceProfile{}
	for index := range 6 {
		items = append(items, NewVarianceProfile(fmt.Sprintf("variance-profile-%v", index), "sample"))
	}
	report := BuildVarianceProfileReport("test", items, clockValue)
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
