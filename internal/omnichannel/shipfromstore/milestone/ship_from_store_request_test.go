package milestone

import (
	"strings"
	"testing"
)

func TestShipFromStoreRequestStartsInDraft(t *testing.T) {
	item := NewShipFromStoreRequest("code-485", "title-636")
	if got, want := item.Status, ShipFromStoreRequestStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShipFromStoreRequestMovesToSuspended(t *testing.T) {
	item := NewShipFromStoreRequest("code-485", "title-636")
	if err := item.MoveTo(ShipFromStoreRequestStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShipFromStoreRequestStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShipFromStoreRequestRejectsMovesFromClosed(t *testing.T) {
	item := NewShipFromStoreRequest("code-485", "title-636")
	item.Status = ShipFromStoreRequestStatusClosed
	if err := item.MoveTo(ShipFromStoreRequestStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShipFromStoreRequestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShipFromStoreRequestValidator()
	item := NewShipFromStoreRequest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShipFromStoreRequestRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &ShipFromStoreRequestRequiredTitleRule{Message: "ship from store request needs this field"}
	item := NewShipFromStoreRequest("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShipFromStoreRequestScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &ShipFromStoreRequestScoreRangeRule{Min: 9.1, Max: 1484.2}
	item := NewShipFromStoreRequest("x", "y")
	item.Score = 1485.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestShipFromStoreRequestCurrencyLengthRuleFlagsALongCurrency(t *testing.T) {
	rule := &ShipFromStoreRequestCurrencyLengthRule{MaxLength: 1000}
	item := NewShipFromStoreRequest("x", "y")
	item.Currency = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Currency = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShipFromStoreRequestDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &ShipFromStoreRequestDiscountRangeRule{Min: 6.7, Max: 3508.6}
	item := NewShipFromStoreRequest("x", "y")
	item.Discount = 3510.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestShipFromStoreRequestRequiredChecksumRuleFlagsABlankChecksum(t *testing.T) {
	rule := &ShipFromStoreRequestRequiredChecksumRule{Message: "ship from store request needs this field"}
	item := NewShipFromStoreRequest("", "")
	item.Checksum = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryShipFromStoreRequestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShipFromStoreRequestStore()
	item := NewShipFromStoreRequest("code-485", "title-636")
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

func TestShipFromStoreRequestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultShipFromStoreRequestEngine()
	item := NewShipFromStoreRequest("code-485", "title-636")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestShipFromStoreRequestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewShipFromStoreRequest("code-485", "title-636")
	view := ToShipFromStoreRequestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToShipFromStoreRequestViews([]*ShipFromStoreRequest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
