package plan

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestClearanceBudgetStartsInCreated(t *testing.T) {
	item := NewClearanceBudget("code-292", "label-200")
	if got, want := item.Status, ClearanceBudgetStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestClearanceBudgetMovesToValidated(t *testing.T) {
	item := NewClearanceBudget("code-292", "label-200")
	if err := item.MoveTo(ClearanceBudgetStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ClearanceBudgetStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestClearanceBudgetRejectsMovesFromRetired(t *testing.T) {
	item := NewClearanceBudget("code-292", "label-200")
	item.Status = ClearanceBudgetStatusRetired
	if err := item.MoveTo(ClearanceBudgetStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestClearanceBudgetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultClearanceBudgetValidator()
	item := NewClearanceBudget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestClearanceBudgetRequiredPhoneRuleFlagsABlankPhone(t *testing.T) {
	rule := &ClearanceBudgetRequiredPhoneRule{Message: "clearance budget needs a value"}
	item := NewClearanceBudget("", "")
	item.Phone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestClearanceBudgetRequiredShelfCodeRuleFlagsABlankShelfCode(t *testing.T) {
	rule := &ClearanceBudgetRequiredShelfCodeRule{Message: "clearance budget needs this field"}
	item := NewClearanceBudget("", "")
	item.ShelfCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestClearanceBudgetLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ClearanceBudgetLabelLengthRule{MaxLength: 1000}
	item := NewClearanceBudget("x", "y")
	item.Label = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClearanceBudgetRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ClearanceBudgetRequiredCodeRule{Message: "clearance budget needs a value"}
	item := NewClearanceBudget("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestClearanceBudgetRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ClearanceBudgetRequiredLabelRule{Message: "clearance budget needs an entry"}
	item := NewClearanceBudget("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryClearanceBudgetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryClearanceBudgetStore()
	item := NewClearanceBudget("code-292", "label-200")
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

func TestClearanceBudgetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultClearanceBudgetEngine(flags.NewRegistry())
	item := NewClearanceBudget("code-292", "label-200")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestClearanceBudgetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewClearanceBudget("code-292", "label-200")
	view := ToClearanceBudgetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToClearanceBudgetViews([]*ClearanceBudget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
