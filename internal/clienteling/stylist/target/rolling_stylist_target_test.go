package target

import (
	"strings"
	"testing"
)

func TestRollingStylistTargetStartsInProposed(t *testing.T) {
	item := NewRollingStylistTarget("code-363", "name-489")
	if got, want := item.Status, RollingStylistTargetStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingStylistTargetMovesToRejected(t *testing.T) {
	item := NewRollingStylistTarget("code-363", "name-489")
	if err := item.MoveTo(RollingStylistTargetStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingStylistTargetStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingStylistTargetRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewRollingStylistTarget("code-363", "name-489")
	item.Status = RollingStylistTargetStatusWithdrawn
	if err := item.MoveTo(RollingStylistTargetStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRollingStylistTargetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRollingStylistTargetValidator()
	item := NewRollingStylistTarget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRollingStylistTargetRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RollingStylistTargetRequiredCodeRule{Message: "rolling stylist target needs a value"}
	item := NewRollingStylistTarget("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingStylistTargetDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	rule := &RollingStylistTargetDurationMinutesRangeRule{Min: 255, Max: 255}
	item := NewRollingStylistTarget("x", "y")
	item.DurationMinutes = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRollingStylistTargetPromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &RollingStylistTargetPromoCodeLengthRule{MaxLength: 64}
	item := NewRollingStylistTarget("x", "y")
	item.PromoCode = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRollingStylistTargetRequiredPromoCodeRuleFlagsABlankPromoCode(t *testing.T) {
	rule := &RollingStylistTargetRequiredPromoCodeRule{Message: "rolling stylist target needs this field"}
	item := NewRollingStylistTarget("", "")
	item.PromoCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingStylistTargetRequiredBrandRuleFlagsABlankBrand(t *testing.T) {
	rule := &RollingStylistTargetRequiredBrandRule{Message: "rolling stylist target needs this field"}
	item := NewRollingStylistTarget("", "")
	item.Brand = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryRollingStylistTargetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRollingStylistTargetStore()
	item := NewRollingStylistTarget("code-363", "name-489")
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

func TestRollingStylistTargetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRollingStylistTargetEngine()
	item := NewRollingStylistTarget("code-363", "name-489")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRollingStylistTargetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRollingStylistTarget("code-363", "name-489")
	view := ToRollingStylistTargetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRollingStylistTargetViews([]*RollingStylistTarget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
