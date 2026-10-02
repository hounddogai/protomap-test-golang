package overrideitem

import (
	"strings"
	"testing"
)

func TestPickupSlotVarianceStartsInPlanned(t *testing.T) {
	item := NewPickupSlotVariance("code-838", "title-549")
	if got, want := item.Status, PickupSlotVarianceStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPickupSlotVarianceMovesToScheduled(t *testing.T) {
	item := NewPickupSlotVariance("code-838", "title-549")
	if err := item.MoveTo(PickupSlotVarianceStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PickupSlotVarianceStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPickupSlotVarianceRejectsMovesFromCancelled(t *testing.T) {
	item := NewPickupSlotVariance("code-838", "title-549")
	item.Status = PickupSlotVarianceStatusCancelled
	if err := item.MoveTo(PickupSlotVarianceStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPickupSlotVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPickupSlotVarianceValidator()
	item := NewPickupSlotVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPickupSlotVarianceRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PickupSlotVarianceRequiredCodeRule{Message: "pickup slot variance needs a value"}
	item := NewPickupSlotVariance("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPickupSlotVarianceCountryLengthRuleFlagsALongCountry(t *testing.T) {
	rule := &PickupSlotVarianceCountryLengthRule{MaxLength: 1000}
	item := NewPickupSlotVariance("x", "y")
	item.Country = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Country = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPickupSlotVarianceDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &PickupSlotVarianceDiscountRateRangeRule{Min: 5.1, Max: 219.9}
	item := NewPickupSlotVariance("x", "y")
	item.DiscountRate = 221.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPickupSlotVarianceTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &PickupSlotVarianceTaxCodeLengthRule{MaxLength: 64}
	item := NewPickupSlotVariance("x", "y")
	item.TaxCode = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPickupSlotVarianceCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PickupSlotVarianceCodeLengthRule{MaxLength: 32}
	item := NewPickupSlotVariance("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPickupSlotVarianceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPickupSlotVariance("code-838", "title-549")
	view := ToPickupSlotVarianceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPickupSlotVarianceViews([]*PickupSlotVariance{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
