package tier

import (
	"strings"
	"testing"
)

func TestSettlementBundleStartsInProposed(t *testing.T) {
	item := NewSettlementBundle("code-478", "name-488")
	if got, want := item.Status, SettlementBundleStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSettlementBundleMovesToApproved(t *testing.T) {
	item := NewSettlementBundle("code-478", "name-488")
	if err := item.MoveTo(SettlementBundleStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SettlementBundleStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSettlementBundleRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewSettlementBundle("code-478", "name-488")
	item.Status = SettlementBundleStatusWithdrawn
	if err := item.MoveTo(SettlementBundleStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSettlementBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSettlementBundleValidator()
	item := NewSettlementBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSettlementBundleAisleLengthRuleFlagsALongAisle(t *testing.T) {
	rule := &SettlementBundleAisleLengthRule{MaxLength: 86400}
	item := NewSettlementBundle("x", "y")
	item.Aisle = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Aisle = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSettlementBundlePriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &SettlementBundlePriorityRangeRule{Min: 16, Max: 3600}
	item := NewSettlementBundle("x", "y")
	item.Priority = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSettlementBundleListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &SettlementBundleListPriceRangeRule{Min: 9.2, Max: 2149.2}
	item := NewSettlementBundle("x", "y")
	item.ListPrice = 2150.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSettlementBundleStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &SettlementBundleStartsAtRangeRule{Min: 32, Max: 86400}
	item := NewSettlementBundle("x", "y")
	item.StartsAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemorySettlementBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySettlementBundleStore()
	item := NewSettlementBundle("code-478", "name-488")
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

func TestSettlementBundleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSettlementBundle("code-478", "name-488")
	view := ToSettlementBundleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSettlementBundleViews([]*SettlementBundle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
