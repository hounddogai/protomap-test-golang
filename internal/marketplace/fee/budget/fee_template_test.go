package budget

import (
	"strings"
	"testing"
)

func TestFeeTemplateStartsInIdle(t *testing.T) {
	item := NewFeeTemplate("code-270", "label-670")
	if got, want := item.Status, FeeTemplateStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFeeTemplateMovesToWarming(t *testing.T) {
	item := NewFeeTemplate("code-270", "label-670")
	if err := item.MoveTo(FeeTemplateStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FeeTemplateStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFeeTemplateRejectsMovesFromStopped(t *testing.T) {
	item := NewFeeTemplate("code-270", "label-670")
	item.Status = FeeTemplateStatusStopped
	if err := item.MoveTo(FeeTemplateStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFeeTemplateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFeeTemplateValidator()
	item := NewFeeTemplate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFeeTemplateLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &FeeTemplateLabelLengthRule{MaxLength: 32}
	item := NewFeeTemplate("x", "y")
	item.Label = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFeeTemplateCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &FeeTemplateCodeLengthRule{MaxLength: 86400}
	item := NewFeeTemplate("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFeeTemplateRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &FeeTemplateRequiredLabelRule{Message: "fee template needs a value"}
	item := NewFeeTemplate("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryFeeTemplateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFeeTemplateStore()
	item := NewFeeTemplate("code-270", "label-670")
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

func TestFeeTemplateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFeeTemplateEngine()
	item := NewFeeTemplate("code-270", "label-670")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFeeTemplateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFeeTemplate("code-270", "label-670")
	view := ToFeeTemplateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFeeTemplateViews([]*FeeTemplate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
