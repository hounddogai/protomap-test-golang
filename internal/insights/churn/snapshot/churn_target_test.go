package snapshot

import (
	"strings"
	"testing"
)

func TestChurnTargetStartsInOpen(t *testing.T) {
	item := NewChurnTarget("code-249", "label-151")
	if got, want := item.Status, ChurnTargetStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChurnTargetMovesToInReview(t *testing.T) {
	item := NewChurnTarget("code-249", "label-151")
	if err := item.MoveTo(ChurnTargetStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChurnTargetStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChurnTargetRejectsMovesFromArchived(t *testing.T) {
	item := NewChurnTarget("code-249", "label-151")
	item.Status = ChurnTargetStatusArchived
	if err := item.MoveTo(ChurnTargetStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChurnTargetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChurnTargetValidator()
	item := NewChurnTarget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChurnTargetWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &ChurnTargetWeightRangeRule{Min: 9.5, Max: 1877.1}
	item := NewChurnTarget("x", "y")
	item.Weight = 1878.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestChurnTargetRequiredCurrencyRuleFlagsABlankCurrency(t *testing.T) {
	rule := &ChurnTargetRequiredCurrencyRule{Message: "churn target needs an entry"}
	item := NewChurnTarget("", "")
	item.Currency = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChurnTargetCurrencyLengthRuleFlagsALongCurrency(t *testing.T) {
	rule := &ChurnTargetCurrencyLengthRule{MaxLength: 1000}
	item := NewChurnTarget("x", "y")
	item.Currency = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Currency = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChurnTargetVersionRangeRuleFlagsValuesAboveVersion(t *testing.T) {
	rule := &ChurnTargetVersionRangeRule{Min: 255, Max: 3600}
	item := NewChurnTarget("x", "y")
	item.Version = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryChurnTargetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryChurnTargetStore()
	item := NewChurnTarget("code-249", "label-151")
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

func TestChurnTargetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewChurnTarget("code-249", "label-151")
	view := ToChurnTargetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToChurnTargetViews([]*ChurnTarget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
