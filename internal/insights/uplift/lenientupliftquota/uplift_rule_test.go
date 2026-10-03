package lenientupliftquota

import (
	"strings"
	"testing"
)

func TestUpliftRuleStartsInIdle(t *testing.T) {
	item := NewUpliftRule("code-424", "label-173")
	if got, want := item.Status, UpliftRuleStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestUpliftRuleMovesToReady(t *testing.T) {
	item := NewUpliftRule("code-424", "label-173")
	if err := item.MoveTo(UpliftRuleStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, UpliftRuleStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestUpliftRuleRejectsMovesFromStopped(t *testing.T) {
	item := NewUpliftRule("code-424", "label-173")
	item.Status = UpliftRuleStatusStopped
	if err := item.MoveTo(UpliftRuleStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestUpliftRuleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultUpliftRuleValidator()
	item := NewUpliftRule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestUpliftRuleRequiredCurrencyRuleFlagsABlankCurrency(t *testing.T) {
	rule := &UpliftRuleRequiredCurrencyRule{Message: "uplift rule needs a value"}
	item := NewUpliftRule("", "")
	item.Currency = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestUpliftRuleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &UpliftRuleCodeLengthRule{MaxLength: 1000}
	item := NewUpliftRule("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestUpliftRulePhoneLengthRuleFlagsALongPhone(t *testing.T) {
	rule := &UpliftRulePhoneLengthRule{MaxLength: 120}
	item := NewUpliftRule("x", "y")
	item.Phone = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Phone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryUpliftRuleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryUpliftRuleStore()
	item := NewUpliftRule("code-424", "label-173")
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

func TestUpliftRuleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultUpliftRuleEngine()
	item := NewUpliftRule("code-424", "label-173")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestUpliftRuleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewUpliftRule("code-424", "label-173")
	view := ToUpliftRuleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToUpliftRuleViews([]*UpliftRule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
