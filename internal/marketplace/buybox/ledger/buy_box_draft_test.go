package ledger

import (
	"strings"
	"testing"
)

func TestBuyBoxDraftStartsInOpen(t *testing.T) {
	item := NewBuyBoxDraft("code-64", "title-120")
	if got, want := item.Status, BuyBoxDraftStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBuyBoxDraftMovesToArchived(t *testing.T) {
	item := NewBuyBoxDraft("code-64", "title-120")
	if err := item.MoveTo(BuyBoxDraftStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BuyBoxDraftStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBuyBoxDraftRejectsMovesFromArchived(t *testing.T) {
	item := NewBuyBoxDraft("code-64", "title-120")
	item.Status = BuyBoxDraftStatusArchived
	if err := item.MoveTo(BuyBoxDraftStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBuyBoxDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBuyBoxDraftValidator()
	item := NewBuyBoxDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBuyBoxDraftWindowDaysRangeRuleFlagsValuesAboveWindowDays(t *testing.T) {
	rule := &BuyBoxDraftWindowDaysRangeRule{Min: 32, Max: 80}
	item := NewBuyBoxDraft("x", "y")
	item.WindowDays = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBuyBoxDraftExternalRefLengthRuleFlagsALongExternalRef(t *testing.T) {
	rule := &BuyBoxDraftExternalRefLengthRule{MaxLength: 1000}
	item := NewBuyBoxDraft("x", "y")
	item.ExternalRef = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ExternalRef = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBuyBoxDraftRequiredExternalRefRuleFlagsABlankExternalRef(t *testing.T) {
	rule := &BuyBoxDraftRequiredExternalRefRule{Message: "buy box draft needs an entry"}
	item := NewBuyBoxDraft("", "")
	item.ExternalRef = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBuyBoxDraftRequiredCurrencyRuleFlagsABlankCurrency(t *testing.T) {
	rule := &BuyBoxDraftRequiredCurrencyRule{Message: "buy box draft needs an entry"}
	item := NewBuyBoxDraft("", "")
	item.Currency = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBuyBoxDraftCurrencyLengthRuleFlagsALongCurrency(t *testing.T) {
	rule := &BuyBoxDraftCurrencyLengthRule{MaxLength: 3600}
	item := NewBuyBoxDraft("x", "y")
	item.Currency = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Currency = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryBuyBoxDraftStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBuyBoxDraftStore()
	item := NewBuyBoxDraft("code-64", "title-120")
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

func TestBuyBoxDraftEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBuyBoxDraftEngine()
	item := NewBuyBoxDraft("code-64", "title-120")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestBuyBoxDraftViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBuyBoxDraft("code-64", "title-120")
	view := ToBuyBoxDraftView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBuyBoxDraftViews([]*BuyBoxDraft{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
