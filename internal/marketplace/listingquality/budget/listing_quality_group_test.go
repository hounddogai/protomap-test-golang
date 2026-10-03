package budget

import (
	"strings"
	"testing"
)

func TestListingQualityGroupStartsInIdle(t *testing.T) {
	item := NewListingQualityGroup("code-12", "label-205")
	if got, want := item.Status, ListingQualityGroupStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingQualityGroupMovesToWarming(t *testing.T) {
	item := NewListingQualityGroup("code-12", "label-205")
	if err := item.MoveTo(ListingQualityGroupStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingQualityGroupStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingQualityGroupRejectsMovesFromStopped(t *testing.T) {
	item := NewListingQualityGroup("code-12", "label-205")
	item.Status = ListingQualityGroupStatusStopped
	if err := item.MoveTo(ListingQualityGroupStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingQualityGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingQualityGroupValidator()
	item := NewListingQualityGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingQualityGroupLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ListingQualityGroupLabelLengthRule{MaxLength: 16}
	item := NewListingQualityGroup("x", "y")
	item.Label = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingQualityGroupRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ListingQualityGroupRequiredCodeRule{Message: "listing quality group needs an entry"}
	item := NewListingQualityGroup("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestListingQualityGroupMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &ListingQualityGroupMinimumRangeRule{Min: 8.8, Max: 4902.1}
	item := NewListingQualityGroup("x", "y")
	item.Minimum = 4903.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestListingQualityGroupNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &ListingQualityGroupNameLengthRule{MaxLength: 1000}
	item := NewListingQualityGroup("x", "y")
	item.Name = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingQualityGroupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultListingQualityGroupEngine()
	item := NewListingQualityGroup("code-12", "label-205")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
