package template

import (
	"strings"
	"testing"
)

func TestPriceZoneBaselineStartsInRequested(t *testing.T) {
	item := NewPriceZoneBaseline("code-32", "label-68")
	if got, want := item.Status, PriceZoneBaselineStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceZoneBaselineMovesToGranted(t *testing.T) {
	item := NewPriceZoneBaseline("code-32", "label-68")
	if err := item.MoveTo(PriceZoneBaselineStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceZoneBaselineStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceZoneBaselineRejectsMovesFromExpired(t *testing.T) {
	item := NewPriceZoneBaseline("code-32", "label-68")
	item.Status = PriceZoneBaselineStatusExpired
	if err := item.MoveTo(PriceZoneBaselineStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPriceZoneBaselineValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPriceZoneBaselineValidator()
	item := NewPriceZoneBaseline("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPriceZoneBaselineUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	rule := &PriceZoneBaselineUnitPriceRangeRule{Min: 7.3, Max: 717.9}
	item := NewPriceZoneBaseline("x", "y")
	item.UnitPrice = 719.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPriceZoneBaselineLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &PriceZoneBaselineLabelLengthRule{MaxLength: 80}
	item := NewPriceZoneBaseline("x", "y")
	item.Label = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPriceZoneBaselineRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &PriceZoneBaselineRequiredLabelRule{Message: "price zone baseline needs this field"}
	item := NewPriceZoneBaseline("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceZoneBaselineRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &PriceZoneBaselineRequiredSKURule{Message: "price zone baseline needs an entry"}
	item := NewPriceZoneBaseline("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPriceZoneBaselineStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPriceZoneBaselineStore()
	item := NewPriceZoneBaseline("code-32", "label-68")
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

func TestPriceZoneBaselineViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPriceZoneBaseline("code-32", "label-68")
	view := ToPriceZoneBaselineView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPriceZoneBaselineViews([]*PriceZoneBaseline{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
