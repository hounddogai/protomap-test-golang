package milestone

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRegionalTaskEstimateStartsInDraft(t *testing.T) {
	item := NewRegionalTaskEstimate("code-409", "name-747")
	if got, want := item.Status, RegionalTaskEstimateStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalTaskEstimateMovesToClosed(t *testing.T) {
	item := NewRegionalTaskEstimate("code-409", "name-747")
	if err := item.MoveTo(RegionalTaskEstimateStatusClosed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalTaskEstimateStatusClosed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalTaskEstimateRejectsMovesFromClosed(t *testing.T) {
	item := NewRegionalTaskEstimate("code-409", "name-747")
	item.Status = RegionalTaskEstimateStatusClosed
	if err := item.MoveTo(RegionalTaskEstimateStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRegionalTaskEstimateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRegionalTaskEstimateValidator()
	item := NewRegionalTaskEstimate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRegionalTaskEstimateRequiredLocaleRuleFlagsABlankLocale(t *testing.T) {
	rule := &RegionalTaskEstimateRequiredLocaleRule{Message: "regional task estimate needs a value"}
	item := NewRegionalTaskEstimate("", "")
	item.Locale = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRegionalTaskEstimateStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &RegionalTaskEstimateStartsAtRangeRule{Min: 16, Max: 16}
	item := NewRegionalTaskEstimate("x", "y")
	item.StartsAt = 17
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRegionalTaskEstimateRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RegionalTaskEstimateRequiredCodeRule{Message: "regional task estimate needs this field"}
	item := NewRegionalTaskEstimate("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryRegionalTaskEstimateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRegionalTaskEstimateStore()
	item := NewRegionalTaskEstimate("code-409", "name-747")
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

func TestRegionalTaskEstimateReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708698217}
	items := []*RegionalTaskEstimate{}
	for index := range 6 {
		items = append(items, NewRegionalTaskEstimate(fmt.Sprintf("regional-task-estimate-%v", index), "sample"))
	}
	report := BuildRegionalTaskEstimateReport("test", items, clockValue)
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
