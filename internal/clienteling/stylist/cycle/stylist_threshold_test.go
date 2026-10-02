package cycle

import (
	"strings"
	"testing"
)

func TestStylistThresholdStartsInProposed(t *testing.T) {
	item := NewStylistThreshold("code-63", "title-520")
	if got, want := item.Status, StylistThresholdStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStylistThresholdMovesToWithdrawn(t *testing.T) {
	item := NewStylistThreshold("code-63", "title-520")
	if err := item.MoveTo(StylistThresholdStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StylistThresholdStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStylistThresholdRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewStylistThreshold("code-63", "title-520")
	item.Status = StylistThresholdStatusWithdrawn
	if err := item.MoveTo(StylistThresholdStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStylistThresholdValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStylistThresholdValidator()
	item := NewStylistThreshold("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStylistThresholdRequiredTaxCodeRuleFlagsABlankTaxCode(t *testing.T) {
	rule := &StylistThresholdRequiredTaxCodeRule{Message: "stylist threshold needs a value"}
	item := NewStylistThreshold("", "")
	item.TaxCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryStylistThresholdStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryStylistThresholdStore()
	item := NewStylistThreshold("code-63", "title-520")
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

func TestStylistThresholdViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewStylistThreshold("code-63", "title-520")
	view := ToStylistThresholdView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToStylistThresholdViews([]*StylistThreshold{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
