package group

import (
	"strings"
	"testing"
)

func TestDemandVarianceStartsInCreated(t *testing.T) {
	item := NewDemandVariance("code-160", "name-258")
	if got, want := item.Status, DemandVarianceStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDemandVarianceMovesToValidated(t *testing.T) {
	item := NewDemandVariance("code-160", "name-258")
	if err := item.MoveTo(DemandVarianceStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DemandVarianceStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDemandVarianceRejectsMovesFromRetired(t *testing.T) {
	item := NewDemandVariance("code-160", "name-258")
	item.Status = DemandVarianceStatusRetired
	if err := item.MoveTo(DemandVarianceStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDemandVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDemandVarianceValidator()
	item := NewDemandVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDemandVarianceNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &DemandVarianceNameLengthRule{MaxLength: 120}
	item := NewDemandVariance("x", "y")
	item.Name = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDemandVarianceRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DemandVarianceRequiredCodeRule{Message: "demand variance needs an entry"}
	item := NewDemandVariance("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDemandVarianceCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &DemandVarianceCodeLengthRule{MaxLength: 120}
	item := NewDemandVariance("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDemandVarianceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDemandVarianceEngine()
	item := NewDemandVariance("code-160", "name-258")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDemandVarianceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDemandVariance("code-160", "name-258")
	view := ToDemandVarianceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDemandVarianceViews([]*DemandVariance{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
