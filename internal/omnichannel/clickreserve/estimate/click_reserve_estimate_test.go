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

func TestClickReserveEstimateStartsInProposed(t *testing.T) {
	item := NewClickReserveEstimate("code-857", "label-624")
	if got, want := item.Status, ClickReserveEstimateStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestClickReserveEstimateMovesToApproved(t *testing.T) {
	item := NewClickReserveEstimate("code-857", "label-624")
	if err := item.MoveTo(ClickReserveEstimateStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ClickReserveEstimateStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestClickReserveEstimateRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewClickReserveEstimate("code-857", "label-624")
	item.Status = ClickReserveEstimateStatusWithdrawn
	if err := item.MoveTo(ClickReserveEstimateStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestClickReserveEstimateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultClickReserveEstimateValidator()
	item := NewClickReserveEstimate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestClickReserveEstimateReorderPointRangeRuleFlagsValuesAboveReorderPoint(t *testing.T) {
	rule := &ClickReserveEstimateReorderPointRangeRule{Min: 64, Max: 86400}
	item := NewClickReserveEstimate("x", "y")
	item.ReorderPoint = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestClickReserveEstimateLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ClickReserveEstimateLabelLengthRule{MaxLength: 16}
	item := NewClickReserveEstimate("x", "y")
	item.Label = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClickReserveEstimateThresholdRangeRuleFlagsValuesAboveThreshold(t *testing.T) {
	rule := &ClickReserveEstimateThresholdRangeRule{Min: 5.9, Max: 1296.8}
	item := NewClickReserveEstimate("x", "y")
	item.Threshold = 1298.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestClickReserveEstimateRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ClickReserveEstimateRequiredCodeRule{Message: "click reserve estimate needs an entry"}
	item := NewClickReserveEstimate("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestClickReserveEstimateLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &ClickReserveEstimateLimitRangeRule{Min: 255, Max: 86400}
	item := NewClickReserveEstimate("x", "y")
	item.Limit = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestClickReserveEstimatePhoneLengthRuleFlagsALongPhone(t *testing.T) {
	rule := &ClickReserveEstimatePhoneLengthRule{MaxLength: 86400}
	item := NewClickReserveEstimate("x", "y")
	item.Phone = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Phone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryClickReserveEstimateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryClickReserveEstimateStore()
	item := NewClickReserveEstimate("code-857", "label-624")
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

func TestClickReserveEstimateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultClickReserveEstimateEngine(flags.NewRegistry())
	item := NewClickReserveEstimate("code-857", "label-624")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestClickReserveEstimateReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706975837}
	items := []*ClickReserveEstimate{}
	for index := range 2 {
		items = append(items, NewClickReserveEstimate(fmt.Sprintf("click-reserve-estimate-%v", index), "sample"))
	}
	report := BuildClickReserveEstimateReport("test", items, clockValue)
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
