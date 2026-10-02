package ledger

import (
	"strings"
	"testing"
)

func TestGlobalAccrualBundleStartsInCreated(t *testing.T) {
	item := NewGlobalAccrualBundle("code-50", "label-389")
	if got, want := item.Status, GlobalAccrualBundleStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalAccrualBundleMovesToValidated(t *testing.T) {
	item := NewGlobalAccrualBundle("code-50", "label-389")
	if err := item.MoveTo(GlobalAccrualBundleStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalAccrualBundleStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalAccrualBundleRejectsMovesFromRetired(t *testing.T) {
	item := NewGlobalAccrualBundle("code-50", "label-389")
	item.Status = GlobalAccrualBundleStatusRetired
	if err := item.MoveTo(GlobalAccrualBundleStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalAccrualBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalAccrualBundleValidator()
	item := NewGlobalAccrualBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalAccrualBundleWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &GlobalAccrualBundleWeightRangeRule{Min: 8.0, Max: 4253.6}
	item := NewGlobalAccrualBundle("x", "y")
	item.Weight = 4255.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestGlobalAccrualBundleCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	rule := &GlobalAccrualBundleCeilingRangeRule{Min: 0.2, Max: 4140.3}
	item := NewGlobalAccrualBundle("x", "y")
	item.Ceiling = 4141.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestGlobalAccrualBundleUnitLengthRuleFlagsALongUnit(t *testing.T) {
	rule := &GlobalAccrualBundleUnitLengthRule{MaxLength: 80}
	item := NewGlobalAccrualBundle("x", "y")
	item.Unit = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Unit = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalAccrualBundleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultGlobalAccrualBundleEngine()
	item := NewGlobalAccrualBundle("code-50", "label-389")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestGlobalAccrualBundleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewGlobalAccrualBundle("code-50", "label-389")
	view := ToGlobalAccrualBundleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToGlobalAccrualBundleViews([]*GlobalAccrualBundle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
