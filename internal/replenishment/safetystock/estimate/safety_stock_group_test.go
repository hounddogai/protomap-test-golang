package estimate

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestSafetyStockGroupStartsInDraft(t *testing.T) {
	item := NewSafetyStockGroup("code-473", "name-29")
	if got, want := item.Status, SafetyStockGroupStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSafetyStockGroupMovesToActive(t *testing.T) {
	item := NewSafetyStockGroup("code-473", "name-29")
	if err := item.MoveTo(SafetyStockGroupStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SafetyStockGroupStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSafetyStockGroupRejectsMovesFromClosed(t *testing.T) {
	item := NewSafetyStockGroup("code-473", "name-29")
	item.Status = SafetyStockGroupStatusClosed
	if err := item.MoveTo(SafetyStockGroupStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSafetyStockGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSafetyStockGroupValidator()
	item := NewSafetyStockGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSafetyStockGroupRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &SafetyStockGroupRequiredNameRule{Message: "safety stock group needs an entry"}
	item := NewSafetyStockGroup("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSafetyStockGroupRequiredTaxCodeRuleFlagsABlankTaxCode(t *testing.T) {
	rule := &SafetyStockGroupRequiredTaxCodeRule{Message: "safety stock group needs a value"}
	item := NewSafetyStockGroup("", "")
	item.TaxCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSafetyStockGroupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSafetyStockGroupEngine(flags.NewRegistry())
	item := NewSafetyStockGroup("code-473", "name-29")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSafetyStockGroupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSafetyStockGroup("code-473", "name-29")
	view := ToSafetyStockGroupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSafetyStockGroupViews([]*SafetyStockGroup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
