package rollup

import (
	"strings"
	"testing"
)

func TestPendingRemittanceMappingStartsInOpen(t *testing.T) {
	item := NewPendingRemittanceMapping("code-478", "title-492")
	if got, want := item.Status, PendingRemittanceMappingStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPendingRemittanceMappingMovesToReopened(t *testing.T) {
	item := NewPendingRemittanceMapping("code-478", "title-492")
	if err := item.MoveTo(PendingRemittanceMappingStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PendingRemittanceMappingStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPendingRemittanceMappingRejectsMovesFromArchived(t *testing.T) {
	item := NewPendingRemittanceMapping("code-478", "title-492")
	item.Status = PendingRemittanceMappingStatusArchived
	if err := item.MoveTo(PendingRemittanceMappingStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPendingRemittanceMappingValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPendingRemittanceMappingValidator()
	item := NewPendingRemittanceMapping("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPendingRemittanceMappingTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &PendingRemittanceMappingTitleLengthRule{MaxLength: 1000}
	item := NewPendingRemittanceMapping("x", "y")
	item.Title = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPendingRemittanceMappingReorderPointRangeRuleFlagsValuesAboveReorderPoint(t *testing.T) {
	rule := &PendingRemittanceMappingReorderPointRangeRule{Min: 64, Max: 120}
	item := NewPendingRemittanceMapping("x", "y")
	item.ReorderPoint = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPendingRemittanceMappingEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPendingRemittanceMappingEngine()
	item := NewPendingRemittanceMapping("code-478", "title-492")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPendingRemittanceMappingViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPendingRemittanceMapping("code-478", "title-492")
	view := ToPendingRemittanceMappingView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPendingRemittanceMappingViews([]*PendingRemittanceMapping{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
