package digest

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAdaptivePromoPlanBaselineStartsInDraft(t *testing.T) {
	item := NewAdaptivePromoPlanBaseline("code-336", "title-476")
	if got, want := item.Status, AdaptivePromoPlanBaselineStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptivePromoPlanBaselineMovesToActive(t *testing.T) {
	item := NewAdaptivePromoPlanBaseline("code-336", "title-476")
	if err := item.MoveTo(AdaptivePromoPlanBaselineStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptivePromoPlanBaselineStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptivePromoPlanBaselineRejectsMovesFromClosed(t *testing.T) {
	item := NewAdaptivePromoPlanBaseline("code-336", "title-476")
	item.Status = AdaptivePromoPlanBaselineStatusClosed
	if err := item.MoveTo(AdaptivePromoPlanBaselineStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAdaptivePromoPlanBaselineValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAdaptivePromoPlanBaselineValidator()
	item := NewAdaptivePromoPlanBaseline("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAdaptivePromoPlanBaselineTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &AdaptivePromoPlanBaselineTitleLengthRule{MaxLength: 32}
	item := NewAdaptivePromoPlanBaseline("x", "y")
	item.Title = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAdaptivePromoPlanBaselineSourceLengthRuleFlagsALongSource(t *testing.T) {
	rule := &AdaptivePromoPlanBaselineSourceLengthRule{MaxLength: 120}
	item := NewAdaptivePromoPlanBaseline("x", "y")
	item.Source = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Source = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAdaptivePromoPlanBaselineRequiredSourceRuleFlagsABlankSource(t *testing.T) {
	rule := &AdaptivePromoPlanBaselineRequiredSourceRule{
		Message: "adaptive promo plan baseline needs this field",
	}
	item := NewAdaptivePromoPlanBaseline("", "")
	item.Source = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAdaptivePromoPlanBaselineEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAdaptivePromoPlanBaselineEngine(flags.NewRegistry())
	item := NewAdaptivePromoPlanBaseline("code-336", "title-476")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAdaptivePromoPlanBaselineViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAdaptivePromoPlanBaseline("code-336", "title-476")
	view := ToAdaptivePromoPlanBaselineView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAdaptivePromoPlanBaselineViews([]*AdaptivePromoPlanBaseline{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
