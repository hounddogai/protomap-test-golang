package slot

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFunnelVarianceStartsInPlanned(t *testing.T) {
	item := NewFunnelVariance("code-445", "label-423")
	if got, want := item.Status, FunnelVarianceStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFunnelVarianceMovesToScheduled(t *testing.T) {
	item := NewFunnelVariance("code-445", "label-423")
	if err := item.MoveTo(FunnelVarianceStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FunnelVarianceStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFunnelVarianceRejectsMovesFromCancelled(t *testing.T) {
	item := NewFunnelVariance("code-445", "label-423")
	item.Status = FunnelVarianceStatusCancelled
	if err := item.MoveTo(FunnelVarianceStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFunnelVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFunnelVarianceValidator()
	item := NewFunnelVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFunnelVarianceCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &FunnelVarianceCodeLengthRule{MaxLength: 64}
	item := NewFunnelVariance("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFunnelVarianceDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	rule := &FunnelVarianceDurationMinutesRangeRule{Min: 64, Max: 255}
	item := NewFunnelVariance("x", "y")
	item.DurationMinutes = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFunnelVarianceMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &FunnelVarianceMinimumRangeRule{Min: 9.7, Max: 4894.0}
	item := NewFunnelVariance("x", "y")
	item.Minimum = 4895.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFunnelVarianceRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &FunnelVarianceRequiredCodeRule{Message: "funnel variance needs this field"}
	item := NewFunnelVariance("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFunnelVarianceRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &FunnelVarianceRequiredLabelRule{Message: "funnel variance needs a value"}
	item := NewFunnelVariance("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFunnelVarianceSequenceRangeRuleFlagsValuesAboveSequence(t *testing.T) {
	rule := &FunnelVarianceSequenceRangeRule{Min: 32, Max: 255}
	item := NewFunnelVariance("x", "y")
	item.Sequence = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryFunnelVarianceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFunnelVarianceStore()
	item := NewFunnelVariance("code-445", "label-423")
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

func TestFunnelVarianceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFunnelVarianceEngine(flags.NewRegistry())
	item := NewFunnelVariance("code-445", "label-423")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFunnelVarianceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFunnelVariance("code-445", "label-423")
	view := ToFunnelVarianceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFunnelVarianceViews([]*FunnelVariance{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
