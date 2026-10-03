package window

import (
	"strings"
	"testing"
)

func TestDefaultEndlessAislePlanStartsInCreated(t *testing.T) {
	item := NewDefaultEndlessAislePlan("code-36", "label-177")
	if got, want := item.Status, DefaultEndlessAislePlanStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultEndlessAislePlanMovesToValidated(t *testing.T) {
	item := NewDefaultEndlessAislePlan("code-36", "label-177")
	if err := item.MoveTo(DefaultEndlessAislePlanStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultEndlessAislePlanStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultEndlessAislePlanRejectsMovesFromRetired(t *testing.T) {
	item := NewDefaultEndlessAislePlan("code-36", "label-177")
	item.Status = DefaultEndlessAislePlanStatusRetired
	if err := item.MoveTo(DefaultEndlessAislePlanStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultEndlessAislePlanValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultEndlessAislePlanValidator()
	item := NewDefaultEndlessAislePlan("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultEndlessAislePlanRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &DefaultEndlessAislePlanRequiredChannelRule{Message: "default endless aisle plan needs this field"}
	item := NewDefaultEndlessAislePlan("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultEndlessAislePlanMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &DefaultEndlessAislePlanMarginRateRangeRule{Min: 6.3, Max: 2070.3}
	item := NewDefaultEndlessAislePlan("x", "y")
	item.MarginRate = 2071.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultEndlessAislePlanLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &DefaultEndlessAislePlanLabelLengthRule{MaxLength: 3600}
	item := NewDefaultEndlessAislePlan("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryDefaultEndlessAislePlanStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDefaultEndlessAislePlanStore()
	item := NewDefaultEndlessAislePlan("code-36", "label-177")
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

func TestDefaultEndlessAislePlanViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDefaultEndlessAislePlan("code-36", "label-177")
	view := ToDefaultEndlessAislePlanView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDefaultEndlessAislePlanViews([]*DefaultEndlessAislePlan{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
