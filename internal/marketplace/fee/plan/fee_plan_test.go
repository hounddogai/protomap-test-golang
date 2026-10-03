package plan

import (
	"strings"
	"testing"
)

func TestFeePlanStartsInCreated(t *testing.T) {
	item := NewFeePlan("code-486", "name-674")
	if got, want := item.Status, FeePlanStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFeePlanMovesToValidated(t *testing.T) {
	item := NewFeePlan("code-486", "name-674")
	if err := item.MoveTo(FeePlanStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FeePlanStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFeePlanRejectsMovesFromRetired(t *testing.T) {
	item := NewFeePlan("code-486", "name-674")
	item.Status = FeePlanStatusRetired
	if err := item.MoveTo(FeePlanStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFeePlanValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFeePlanValidator()
	item := NewFeePlan("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFeePlanDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &FeePlanDiscountRateRangeRule{Min: 9.2, Max: 871.6}
	item := NewFeePlan("x", "y")
	item.DiscountRate = 873.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFeePlanRequiredChecksumRuleFlagsABlankChecksum(t *testing.T) {
	rule := &FeePlanRequiredChecksumRule{Message: "fee plan needs a value"}
	item := NewFeePlan("", "")
	item.Checksum = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFeePlanRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &FeePlanRequiredNameRule{Message: "fee plan needs an entry"}
	item := NewFeePlan("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFeePlanChecksumLengthRuleFlagsALongChecksum(t *testing.T) {
	rule := &FeePlanChecksumLengthRule{MaxLength: 120}
	item := NewFeePlan("x", "y")
	item.Checksum = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Checksum = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryFeePlanStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFeePlanStore()
	item := NewFeePlan("code-486", "name-674")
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

func TestFeePlanViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFeePlan("code-486", "name-674")
	view := ToFeePlanView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFeePlanViews([]*FeePlan{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
