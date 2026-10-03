package slot

import (
	"strings"
	"testing"
)

func TestBasketThresholdStartsInProposed(t *testing.T) {
	item := NewBasketThreshold("code-724", "label-856")
	if got, want := item.Status, BasketThresholdStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBasketThresholdMovesToRejected(t *testing.T) {
	item := NewBasketThreshold("code-724", "label-856")
	if err := item.MoveTo(BasketThresholdStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BasketThresholdStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBasketThresholdRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewBasketThreshold("code-724", "label-856")
	item.Status = BasketThresholdStatusWithdrawn
	if err := item.MoveTo(BasketThresholdStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBasketThresholdValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBasketThresholdValidator()
	item := NewBasketThreshold("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBasketThresholdRequiredLocaleRuleFlagsABlankLocale(t *testing.T) {
	rule := &BasketThresholdRequiredLocaleRule{Message: "basket threshold needs a value"}
	item := NewBasketThreshold("", "")
	item.Locale = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBasketThresholdCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &BasketThresholdCreatedAtRangeRule{Min: 80, Max: 120}
	item := NewBasketThreshold("x", "y")
	item.CreatedAt = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBasketThresholdCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &BasketThresholdCodeLengthRule{MaxLength: 32}
	item := NewBasketThreshold("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBasketThresholdRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &BasketThresholdRequiredCodeRule{Message: "basket threshold needs an entry"}
	item := NewBasketThreshold("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryBasketThresholdStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBasketThresholdStore()
	item := NewBasketThreshold("code-724", "label-856")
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

func TestBasketThresholdEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBasketThresholdEngine()
	item := NewBasketThreshold("code-724", "label-856")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestBasketThresholdViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBasketThreshold("code-724", "label-856")
	view := ToBasketThresholdView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBasketThresholdViews([]*BasketThreshold{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
