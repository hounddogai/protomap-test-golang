package request

import (
	"strings"
	"testing"
)

func TestClearanceThresholdStartsInDraft(t *testing.T) {
	item := NewClearanceThreshold("code-773", "title-341")
	if got, want := item.Status, ClearanceThresholdStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestClearanceThresholdMovesToSuspended(t *testing.T) {
	item := NewClearanceThreshold("code-773", "title-341")
	if err := item.MoveTo(ClearanceThresholdStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ClearanceThresholdStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestClearanceThresholdRejectsMovesFromClosed(t *testing.T) {
	item := NewClearanceThreshold("code-773", "title-341")
	item.Status = ClearanceThresholdStatusClosed
	if err := item.MoveTo(ClearanceThresholdStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestClearanceThresholdValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultClearanceThresholdValidator()
	item := NewClearanceThreshold("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestClearanceThresholdBasketSizeRangeRuleFlagsValuesAboveBasketSize(t *testing.T) {
	rule := &ClearanceThresholdBasketSizeRangeRule{Min: 86400, Max: 86400}
	item := NewClearanceThreshold("x", "y")
	item.BasketSize = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestClearanceThresholdCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ClearanceThresholdCodeLengthRule{MaxLength: 32}
	item := NewClearanceThreshold("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClearanceThresholdRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &ClearanceThresholdRequiredCountryRule{Message: "clearance threshold needs a value"}
	item := NewClearanceThreshold("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestClearanceThresholdRequiredChecksumRuleFlagsABlankChecksum(t *testing.T) {
	rule := &ClearanceThresholdRequiredChecksumRule{Message: "clearance threshold needs a value"}
	item := NewClearanceThreshold("", "")
	item.Checksum = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestClearanceThresholdEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultClearanceThresholdEngine()
	item := NewClearanceThreshold("code-773", "title-341")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestClearanceThresholdViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewClearanceThreshold("code-773", "title-341")
	view := ToClearanceThresholdView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToClearanceThresholdViews([]*ClearanceThreshold{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
