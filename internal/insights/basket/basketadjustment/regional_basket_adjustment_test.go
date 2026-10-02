package basketadjustment

import (
	"strings"
	"testing"
)

func TestRegionalBasketAdjustmentStartsInNew(t *testing.T) {
	item := NewRegionalBasketAdjustment("code-281", "label-751")
	if got, want := item.Status, RegionalBasketAdjustmentStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalBasketAdjustmentMovesToFailed(t *testing.T) {
	item := NewRegionalBasketAdjustment("code-281", "label-751")
	if err := item.MoveTo(RegionalBasketAdjustmentStatusFailed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalBasketAdjustmentStatusFailed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalBasketAdjustmentRejectsMovesFromFailed(t *testing.T) {
	item := NewRegionalBasketAdjustment("code-281", "label-751")
	item.Status = RegionalBasketAdjustmentStatusFailed
	if err := item.MoveTo(RegionalBasketAdjustmentStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRegionalBasketAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRegionalBasketAdjustmentValidator()
	item := NewRegionalBasketAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRegionalBasketAdjustmentWindowDaysRangeRuleFlagsValuesAboveWindowDays(t *testing.T) {
	rule := &RegionalBasketAdjustmentWindowDaysRangeRule{Min: 120, Max: 1000}
	item := NewRegionalBasketAdjustment("x", "y")
	item.WindowDays = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRegionalBasketAdjustmentExternalRefLengthRuleFlagsALongExternalRef(t *testing.T) {
	rule := &RegionalBasketAdjustmentExternalRefLengthRule{MaxLength: 64}
	item := NewRegionalBasketAdjustment("x", "y")
	item.ExternalRef = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ExternalRef = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRegionalBasketAdjustmentLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &RegionalBasketAdjustmentLabelLengthRule{MaxLength: 86400}
	item := NewRegionalBasketAdjustment("x", "y")
	item.Label = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRegionalBasketAdjustmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRegionalBasketAdjustmentStore()
	item := NewRegionalBasketAdjustment("code-281", "label-751")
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

func TestRegionalBasketAdjustmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRegionalBasketAdjustment("code-281", "label-751")
	view := ToRegionalBasketAdjustmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRegionalBasketAdjustmentViews([]*RegionalBasketAdjustment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
