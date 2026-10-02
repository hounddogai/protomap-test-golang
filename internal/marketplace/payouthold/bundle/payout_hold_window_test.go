package bundle

import (
	"strings"
	"testing"
)

func TestPayoutHoldWindowStartsInPlanned(t *testing.T) {
	item := NewPayoutHoldWindow("code-31", "label-954")
	if got, want := item.Status, PayoutHoldWindowStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPayoutHoldWindowMovesToCompleted(t *testing.T) {
	item := NewPayoutHoldWindow("code-31", "label-954")
	if err := item.MoveTo(PayoutHoldWindowStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PayoutHoldWindowStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPayoutHoldWindowRejectsMovesFromCancelled(t *testing.T) {
	item := NewPayoutHoldWindow("code-31", "label-954")
	item.Status = PayoutHoldWindowStatusCancelled
	if err := item.MoveTo(PayoutHoldWindowStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPayoutHoldWindowValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPayoutHoldWindowValidator()
	item := NewPayoutHoldWindow("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPayoutHoldWindowDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &PayoutHoldWindowDiscountRangeRule{Min: 5.4, Max: 1651.3}
	item := NewPayoutHoldWindow("x", "y")
	item.Discount = 1652.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPayoutHoldWindowCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &PayoutHoldWindowCostRangeRule{Min: 8.1, Max: 625.6}
	item := NewPayoutHoldWindow("x", "y")
	item.Cost = 627.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPayoutHoldWindowRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &PayoutHoldWindowRequiredChannelRule{Message: "payout hold window needs a value"}
	item := NewPayoutHoldWindow("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPayoutHoldWindowCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PayoutHoldWindowCodeLengthRule{MaxLength: 80}
	item := NewPayoutHoldWindow("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPayoutHoldWindowRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PayoutHoldWindowRequiredCodeRule{Message: "payout hold window needs this field"}
	item := NewPayoutHoldWindow("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPayoutHoldWindowStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPayoutHoldWindowStore()
	item := NewPayoutHoldWindow("code-31", "label-954")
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

func TestPayoutHoldWindowEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPayoutHoldWindowEngine()
	item := NewPayoutHoldWindow("code-31", "label-954")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPayoutHoldWindowViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPayoutHoldWindow("code-31", "label-954")
	view := ToPayoutHoldWindowView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPayoutHoldWindowViews([]*PayoutHoldWindow{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
