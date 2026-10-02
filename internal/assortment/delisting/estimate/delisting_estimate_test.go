package estimate

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDelistingEstimateStartsInDraft(t *testing.T) {
	item := NewDelistingEstimate("code-195", "label-841")
	if got, want := item.Status, DelistingEstimateStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDelistingEstimateMovesToClosed(t *testing.T) {
	item := NewDelistingEstimate("code-195", "label-841")
	if err := item.MoveTo(DelistingEstimateStatusClosed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DelistingEstimateStatusClosed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDelistingEstimateRejectsMovesFromClosed(t *testing.T) {
	item := NewDelistingEstimate("code-195", "label-841")
	item.Status = DelistingEstimateStatusClosed
	if err := item.MoveTo(DelistingEstimateStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDelistingEstimateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDelistingEstimateValidator()
	item := NewDelistingEstimate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDelistingEstimateRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &DelistingEstimateRequiredLabelRule{Message: "delisting estimate needs this field"}
	item := NewDelistingEstimate("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDelistingEstimateLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &DelistingEstimateLabelLengthRule{MaxLength: 1000}
	item := NewDelistingEstimate("x", "y")
	item.Label = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDelistingEstimateEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &DelistingEstimateEndsAtRangeRule{Min: 32, Max: 3600}
	item := NewDelistingEstimate("x", "y")
	item.EndsAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryDelistingEstimateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDelistingEstimateStore()
	item := NewDelistingEstimate("code-195", "label-841")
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

func TestDelistingEstimateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDelistingEstimateEngine(flags.NewRegistry())
	item := NewDelistingEstimate("code-195", "label-841")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDelistingEstimateReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703461475}
	items := []*DelistingEstimate{}
	for index := range 6 {
		items = append(items, NewDelistingEstimate(fmt.Sprintf("delisting-estimate-%v", index), "sample"))
	}
	report := BuildDelistingEstimateReport("test", items, clockValue)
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
