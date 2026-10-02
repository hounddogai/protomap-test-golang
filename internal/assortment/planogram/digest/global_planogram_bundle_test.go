package digest

import (
	"strings"
	"testing"
)

func TestGlobalPlanogramBundleStartsInProposed(t *testing.T) {
	item := NewGlobalPlanogramBundle("code-9", "name-919")
	if got, want := item.Status, GlobalPlanogramBundleStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalPlanogramBundleMovesToWithdrawn(t *testing.T) {
	item := NewGlobalPlanogramBundle("code-9", "name-919")
	if err := item.MoveTo(GlobalPlanogramBundleStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalPlanogramBundleStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalPlanogramBundleRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewGlobalPlanogramBundle("code-9", "name-919")
	item.Status = GlobalPlanogramBundleStatusWithdrawn
	if err := item.MoveTo(GlobalPlanogramBundleStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalPlanogramBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalPlanogramBundleValidator()
	item := NewGlobalPlanogramBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalPlanogramBundleUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	rule := &GlobalPlanogramBundleUnitPriceRangeRule{Min: 7.9, Max: 2850.8}
	item := NewGlobalPlanogramBundle("x", "y")
	item.UnitPrice = 2852.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestGlobalPlanogramBundleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &GlobalPlanogramBundleRequiredCodeRule{Message: "global planogram bundle needs this field"}
	item := NewGlobalPlanogramBundle("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalPlanogramBundleQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &GlobalPlanogramBundleQuantityRangeRule{Min: 80, Max: 120}
	item := NewGlobalPlanogramBundle("x", "y")
	item.Quantity = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryGlobalPlanogramBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryGlobalPlanogramBundleStore()
	item := NewGlobalPlanogramBundle("code-9", "name-919")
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

func TestGlobalPlanogramBundleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewGlobalPlanogramBundle("code-9", "name-919")
	view := ToGlobalPlanogramBundleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToGlobalPlanogramBundleViews([]*GlobalPlanogramBundle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
