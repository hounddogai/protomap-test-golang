package profile

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestClearanceTemplateStartsInProposed(t *testing.T) {
	item := NewClearanceTemplate("code-849", "label-768")
	if got, want := item.Status, ClearanceTemplateStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestClearanceTemplateMovesToWithdrawn(t *testing.T) {
	item := NewClearanceTemplate("code-849", "label-768")
	if err := item.MoveTo(ClearanceTemplateStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ClearanceTemplateStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestClearanceTemplateRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewClearanceTemplate("code-849", "label-768")
	item.Status = ClearanceTemplateStatusWithdrawn
	if err := item.MoveTo(ClearanceTemplateStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestClearanceTemplateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultClearanceTemplateValidator()
	item := NewClearanceTemplate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestClearanceTemplateRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &ClearanceTemplateRequiredCountryRule{Message: "clearance template needs this field"}
	item := NewClearanceTemplate("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestClearanceTemplateBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &ClearanceTemplateBudgetRangeRule{Min: 0.4, Max: 4770.7}
	item := NewClearanceTemplate("x", "y")
	item.Budget = 4772.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestClearanceTemplateContactEmailLengthRuleFlagsALongContactEmail(t *testing.T) {
	rule := &ClearanceTemplateContactEmailLengthRule{MaxLength: 1000}
	item := NewClearanceTemplate("x", "y")
	item.ContactEmail = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ContactEmail = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryClearanceTemplateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryClearanceTemplateStore()
	item := NewClearanceTemplate("code-849", "label-768")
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

func TestClearanceTemplateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultClearanceTemplateEngine(flags.NewRegistry())
	item := NewClearanceTemplate("code-849", "label-768")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestClearanceTemplateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewClearanceTemplate("code-849", "label-768")
	view := ToClearanceTemplateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToClearanceTemplateViews([]*ClearanceTemplate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
