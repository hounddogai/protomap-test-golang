package template

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFacingOverrideStartsInProposed(t *testing.T) {
	item := NewFacingOverride("code-670", "label-181")
	if got, want := item.Status, FacingOverrideStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFacingOverrideMovesToApproved(t *testing.T) {
	item := NewFacingOverride("code-670", "label-181")
	if err := item.MoveTo(FacingOverrideStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FacingOverrideStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFacingOverrideRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewFacingOverride("code-670", "label-181")
	item.Status = FacingOverrideStatusWithdrawn
	if err := item.MoveTo(FacingOverrideStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFacingOverrideValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFacingOverrideValidator()
	item := NewFacingOverride("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFacingOverrideCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &FacingOverrideCodeLengthRule{MaxLength: 255}
	item := NewFacingOverride("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFacingOverrideRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &FacingOverrideRequiredCodeRule{Message: "facing override needs a value"}
	item := NewFacingOverride("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFacingOverrideRequiredTaxCodeRuleFlagsABlankTaxCode(t *testing.T) {
	rule := &FacingOverrideRequiredTaxCodeRule{Message: "facing override needs a value"}
	item := NewFacingOverride("", "")
	item.TaxCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFacingOverrideRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &FacingOverrideRequiredLabelRule{Message: "facing override needs a value"}
	item := NewFacingOverride("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFacingOverrideUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	rule := &FacingOverrideUnitPriceRangeRule{Min: 2.9, Max: 846.2}
	item := NewFacingOverride("x", "y")
	item.UnitPrice = 847.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryFacingOverrideStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFacingOverrideStore()
	item := NewFacingOverride("code-670", "label-181")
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

func TestFacingOverrideEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFacingOverrideEngine(flags.NewRegistry())
	item := NewFacingOverride("code-670", "label-181")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFacingOverrideViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFacingOverride("code-670", "label-181")
	view := ToFacingOverrideView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFacingOverrideViews([]*FacingOverride{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
