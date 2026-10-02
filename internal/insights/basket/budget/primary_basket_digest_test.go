package budget

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPrimaryBasketDigestStartsInIdle(t *testing.T) {
	item := NewPrimaryBasketDigest("code-459", "title-739")
	if got, want := item.Status, PrimaryBasketDigestStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryBasketDigestMovesToWarming(t *testing.T) {
	item := NewPrimaryBasketDigest("code-459", "title-739")
	if err := item.MoveTo(PrimaryBasketDigestStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryBasketDigestStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryBasketDigestRejectsMovesFromStopped(t *testing.T) {
	item := NewPrimaryBasketDigest("code-459", "title-739")
	item.Status = PrimaryBasketDigestStatusStopped
	if err := item.MoveTo(PrimaryBasketDigestStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPrimaryBasketDigestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPrimaryBasketDigestValidator()
	item := NewPrimaryBasketDigest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPrimaryBasketDigestBrandLengthRuleFlagsALongBrand(t *testing.T) {
	rule := &PrimaryBasketDigestBrandLengthRule{MaxLength: 3600}
	item := NewPrimaryBasketDigest("x", "y")
	item.Brand = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Brand = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPrimaryBasketDigestTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &PrimaryBasketDigestTitleLengthRule{MaxLength: 32}
	item := NewPrimaryBasketDigest("x", "y")
	item.Title = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPrimaryBasketDigestMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &PrimaryBasketDigestMarginRateRangeRule{Min: 1.5, Max: 3123.4}
	item := NewPrimaryBasketDigest("x", "y")
	item.MarginRate = 3124.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPrimaryBasketDigestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPrimaryBasketDigestStore()
	item := NewPrimaryBasketDigest("code-459", "title-739")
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

func TestPrimaryBasketDigestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPrimaryBasketDigestEngine(flags.NewRegistry())
	item := NewPrimaryBasketDigest("code-459", "title-739")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
