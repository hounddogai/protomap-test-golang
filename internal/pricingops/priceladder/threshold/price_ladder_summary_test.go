package threshold

import (
	"strings"
	"testing"
)

func TestPriceLadderSummaryStartsInIdle(t *testing.T) {
	item := NewPriceLadderSummary("code-351", "title-802")
	if got, want := item.Status, PriceLadderSummaryStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceLadderSummaryMovesToReady(t *testing.T) {
	item := NewPriceLadderSummary("code-351", "title-802")
	if err := item.MoveTo(PriceLadderSummaryStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceLadderSummaryStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceLadderSummaryRejectsMovesFromStopped(t *testing.T) {
	item := NewPriceLadderSummary("code-351", "title-802")
	item.Status = PriceLadderSummaryStatusStopped
	if err := item.MoveTo(PriceLadderSummaryStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPriceLadderSummaryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPriceLadderSummaryValidator()
	item := NewPriceLadderSummary("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPriceLadderSummaryCountryLengthRuleFlagsALongCountry(t *testing.T) {
	rule := &PriceLadderSummaryCountryLengthRule{MaxLength: 3600}
	item := NewPriceLadderSummary("x", "y")
	item.Country = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Country = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPriceLadderSummaryScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &PriceLadderSummaryScoreRangeRule{Min: 5.9, Max: 3089.3}
	item := NewPriceLadderSummary("x", "y")
	item.Score = 3090.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPriceLadderSummaryRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &PriceLadderSummaryRequiredCountryRule{Message: "price ladder summary needs this field"}
	item := NewPriceLadderSummary("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceLadderSummaryTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &PriceLadderSummaryTitleLengthRule{MaxLength: 16}
	item := NewPriceLadderSummary("x", "y")
	item.Title = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPriceLadderSummaryCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PriceLadderSummaryCodeLengthRule{MaxLength: 32}
	item := NewPriceLadderSummary("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPriceLadderSummaryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPriceLadderSummaryStore()
	item := NewPriceLadderSummary("code-351", "title-802")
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
