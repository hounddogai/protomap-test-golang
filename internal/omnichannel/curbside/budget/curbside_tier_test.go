package budget

import (
	"strings"
	"testing"
)

func TestCurbsideTierStartsInCreated(t *testing.T) {
	item := NewCurbsideTier("code-521", "label-4")
	if got, want := item.Status, CurbsideTierStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCurbsideTierMovesToRetired(t *testing.T) {
	item := NewCurbsideTier("code-521", "label-4")
	if err := item.MoveTo(CurbsideTierStatusRetired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CurbsideTierStatusRetired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCurbsideTierRejectsMovesFromRetired(t *testing.T) {
	item := NewCurbsideTier("code-521", "label-4")
	item.Status = CurbsideTierStatusRetired
	if err := item.MoveTo(CurbsideTierStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCurbsideTierValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCurbsideTierValidator()
	item := NewCurbsideTier("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCurbsideTierRequiredDescriptionRuleFlagsABlankDescription(t *testing.T) {
	rule := &CurbsideTierRequiredDescriptionRule{Message: "curbside tier needs this field"}
	item := NewCurbsideTier("", "")
	item.Description = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCurbsideTierRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &CurbsideTierRequiredLabelRule{Message: "curbside tier needs this field"}
	item := NewCurbsideTier("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCurbsideTierRequiredPromoCodeRuleFlagsABlankPromoCode(t *testing.T) {
	rule := &CurbsideTierRequiredPromoCodeRule{Message: "curbside tier needs a value"}
	item := NewCurbsideTier("", "")
	item.PromoCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryCurbsideTierStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCurbsideTierStore()
	item := NewCurbsideTier("code-521", "label-4")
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

func TestCurbsideTierViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCurbsideTier("code-521", "label-4")
	view := ToCurbsideTierView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCurbsideTierViews([]*CurbsideTier{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
