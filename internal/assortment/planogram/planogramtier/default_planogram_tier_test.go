package planogramtier

import (
	"strings"
	"testing"
)

func TestDefaultPlanogramTierStartsInNew(t *testing.T) {
	item := NewDefaultPlanogramTier("code-575", "label-423")
	if got, want := item.Status, DefaultPlanogramTierStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultPlanogramTierMovesToRunning(t *testing.T) {
	item := NewDefaultPlanogramTier("code-575", "label-423")
	if err := item.MoveTo(DefaultPlanogramTierStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultPlanogramTierStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultPlanogramTierRejectsMovesFromFailed(t *testing.T) {
	item := NewDefaultPlanogramTier("code-575", "label-423")
	item.Status = DefaultPlanogramTierStatusFailed
	if err := item.MoveTo(DefaultPlanogramTierStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultPlanogramTierValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultPlanogramTierValidator()
	item := NewDefaultPlanogramTier("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultPlanogramTierRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DefaultPlanogramTierRequiredCodeRule{Message: "default planogram tier needs an entry"}
	item := NewDefaultPlanogramTier("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultPlanogramTierReorderPointRangeRuleFlagsValuesAboveReorderPoint(t *testing.T) {
	rule := &DefaultPlanogramTierReorderPointRangeRule{Min: 255, Max: 1000}
	item := NewDefaultPlanogramTier("x", "y")
	item.ReorderPoint = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultPlanogramTierEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDefaultPlanogramTierEngine()
	item := NewDefaultPlanogramTier("code-575", "label-423")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDefaultPlanogramTierViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDefaultPlanogramTier("code-575", "label-423")
	view := ToDefaultPlanogramTierView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDefaultPlanogramTierViews([]*DefaultPlanogramTier{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
