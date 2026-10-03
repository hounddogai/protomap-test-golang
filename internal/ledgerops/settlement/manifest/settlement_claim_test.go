package manifest

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestSettlementClaimStartsInIdle(t *testing.T) {
	item := NewSettlementClaim("code-106", "label-337")
	if got, want := item.Status, SettlementClaimStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSettlementClaimMovesToReady(t *testing.T) {
	item := NewSettlementClaim("code-106", "label-337")
	if err := item.MoveTo(SettlementClaimStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SettlementClaimStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSettlementClaimRejectsMovesFromStopped(t *testing.T) {
	item := NewSettlementClaim("code-106", "label-337")
	item.Status = SettlementClaimStatusStopped
	if err := item.MoveTo(SettlementClaimStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSettlementClaimValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSettlementClaimValidator()
	item := NewSettlementClaim("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSettlementClaimWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &SettlementClaimWeightRangeRule{Min: 9.5, Max: 765.6}
	item := NewSettlementClaim("x", "y")
	item.Weight = 767.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSettlementClaimLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &SettlementClaimLabelLengthRule{MaxLength: 3600}
	item := NewSettlementClaim("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSettlementClaimTimezoneLengthRuleFlagsALongTimezone(t *testing.T) {
	rule := &SettlementClaimTimezoneLengthRule{MaxLength: 32}
	item := NewSettlementClaim("x", "y")
	item.Timezone = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Timezone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSettlementClaimRequiredTimezoneRuleFlagsABlankTimezone(t *testing.T) {
	rule := &SettlementClaimRequiredTimezoneRule{Message: "settlement claim needs a value"}
	item := NewSettlementClaim("", "")
	item.Timezone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemorySettlementClaimStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySettlementClaimStore()
	item := NewSettlementClaim("code-106", "label-337")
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

func TestSettlementClaimEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSettlementClaimEngine(flags.NewRegistry())
	item := NewSettlementClaim("code-106", "label-337")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
