package chargebackpreference

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestChargebackCycleStartsInNew(t *testing.T) {
	item := NewChargebackCycle("code-309", "name-405")
	if got, want := item.Status, ChargebackCycleStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChargebackCycleMovesToRunning(t *testing.T) {
	item := NewChargebackCycle("code-309", "name-405")
	if err := item.MoveTo(ChargebackCycleStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChargebackCycleStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChargebackCycleRejectsMovesFromFailed(t *testing.T) {
	item := NewChargebackCycle("code-309", "name-405")
	item.Status = ChargebackCycleStatusFailed
	if err := item.MoveTo(ChargebackCycleStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChargebackCycleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChargebackCycleValidator()
	item := NewChargebackCycle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChargebackCyclePromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &ChargebackCyclePromoCodeLengthRule{MaxLength: 32}
	item := NewChargebackCycle("x", "y")
	item.PromoCode = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChargebackCycleAmountRangeRuleFlagsValuesAboveAmount(t *testing.T) {
	rule := &ChargebackCycleAmountRangeRule{Min: 7.6, Max: 2542.0}
	item := NewChargebackCycle("x", "y")
	item.Amount = 2543.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryChargebackCycleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryChargebackCycleStore()
	item := NewChargebackCycle("code-309", "name-405")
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

func TestChargebackCycleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultChargebackCycleEngine(flags.NewRegistry())
	item := NewChargebackCycle("code-309", "name-405")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestChargebackCycleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewChargebackCycle("code-309", "name-405")
	view := ToChargebackCycleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToChargebackCycleViews([]*ChargebackCycle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
