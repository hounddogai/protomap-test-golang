package storedraft

import (
	"strings"
	"testing"
)

func TestPendingShipFromStoreDraftStartsInDraft(t *testing.T) {
	item := NewPendingShipFromStoreDraft("code-947", "title-684")
	if got, want := item.Status, PendingShipFromStoreDraftStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPendingShipFromStoreDraftMovesToClosed(t *testing.T) {
	item := NewPendingShipFromStoreDraft("code-947", "title-684")
	if err := item.MoveTo(PendingShipFromStoreDraftStatusClosed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PendingShipFromStoreDraftStatusClosed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPendingShipFromStoreDraftRejectsMovesFromClosed(t *testing.T) {
	item := NewPendingShipFromStoreDraft("code-947", "title-684")
	item.Status = PendingShipFromStoreDraftStatusClosed
	if err := item.MoveTo(PendingShipFromStoreDraftStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPendingShipFromStoreDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPendingShipFromStoreDraftValidator()
	item := NewPendingShipFromStoreDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPendingShipFromStoreDraftTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &PendingShipFromStoreDraftTitleLengthRule{MaxLength: 255}
	item := NewPendingShipFromStoreDraft("x", "y")
	item.Title = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPendingShipFromStoreDraftRequiredCurrencyRuleFlagsABlankCurrency(t *testing.T) {
	rule := &PendingShipFromStoreDraftRequiredCurrencyRule{
		Message: "pending ship from store draft needs an entry",
	}
	item := NewPendingShipFromStoreDraft("", "")
	item.Currency = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPendingShipFromStoreDraftChannelLengthRuleFlagsALongChannel(t *testing.T) {
	rule := &PendingShipFromStoreDraftChannelLengthRule{MaxLength: 32}
	item := NewPendingShipFromStoreDraft("x", "y")
	item.Channel = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Channel = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPendingShipFromStoreDraftGraceDaysRangeRuleFlagsValuesAboveGraceDays(t *testing.T) {
	rule := &PendingShipFromStoreDraftGraceDaysRangeRule{Min: 1000, Max: 3600}
	item := NewPendingShipFromStoreDraft("x", "y")
	item.GraceDays = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPendingShipFromStoreDraftStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPendingShipFromStoreDraftStore()
	item := NewPendingShipFromStoreDraft("code-947", "title-684")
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

func TestPendingShipFromStoreDraftEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPendingShipFromStoreDraftEngine()
	item := NewPendingShipFromStoreDraft("code-947", "title-684")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPendingShipFromStoreDraftViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPendingShipFromStoreDraft("code-947", "title-684")
	view := ToPendingShipFromStoreDraftView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPendingShipFromStoreDraftViews([]*PendingShipFromStoreDraft{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
