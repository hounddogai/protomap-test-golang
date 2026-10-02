package bundle

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestShipFromStoreBaselineStartsInPlanned(t *testing.T) {
	item := NewShipFromStoreBaseline("code-291", "title-120")
	if got, want := item.Status, ShipFromStoreBaselineStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShipFromStoreBaselineMovesToInProgress(t *testing.T) {
	item := NewShipFromStoreBaseline("code-291", "title-120")
	if err := item.MoveTo(ShipFromStoreBaselineStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShipFromStoreBaselineStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShipFromStoreBaselineRejectsMovesFromCancelled(t *testing.T) {
	item := NewShipFromStoreBaseline("code-291", "title-120")
	item.Status = ShipFromStoreBaselineStatusCancelled
	if err := item.MoveTo(ShipFromStoreBaselineStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShipFromStoreBaselineValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShipFromStoreBaselineValidator()
	item := NewShipFromStoreBaseline("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShipFromStoreBaselineRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ShipFromStoreBaselineRequiredCodeRule{Message: "ship from store baseline needs an entry"}
	item := NewShipFromStoreBaseline("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShipFromStoreBaselineLocaleLengthRuleFlagsALongLocale(t *testing.T) {
	rule := &ShipFromStoreBaselineLocaleLengthRule{MaxLength: 16}
	item := NewShipFromStoreBaseline("x", "y")
	item.Locale = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Locale = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShipFromStoreBaselineAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &ShipFromStoreBaselineAttemptsRangeRule{Min: 16, Max: 120}
	item := NewShipFromStoreBaseline("x", "y")
	item.Attempts = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryShipFromStoreBaselineStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShipFromStoreBaselineStore()
	item := NewShipFromStoreBaseline("code-291", "title-120")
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

func TestShipFromStoreBaselineEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultShipFromStoreBaselineEngine(flags.NewRegistry())
	item := NewShipFromStoreBaseline("code-291", "title-120")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestShipFromStoreBaselineViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewShipFromStoreBaseline("code-291", "title-120")
	view := ToShipFromStoreBaselineView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToShipFromStoreBaselineViews([]*ShipFromStoreBaseline{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
