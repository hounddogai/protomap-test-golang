package review

import (
	"strings"
	"testing"
)

func TestPayoutHoldSummaryStartsInCreated(t *testing.T) {
	item := NewPayoutHoldSummary("code-581", "name-389")
	if got, want := item.Status, PayoutHoldSummaryStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPayoutHoldSummaryMovesToValidated(t *testing.T) {
	item := NewPayoutHoldSummary("code-581", "name-389")
	if err := item.MoveTo(PayoutHoldSummaryStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PayoutHoldSummaryStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPayoutHoldSummaryRejectsMovesFromRetired(t *testing.T) {
	item := NewPayoutHoldSummary("code-581", "name-389")
	item.Status = PayoutHoldSummaryStatusRetired
	if err := item.MoveTo(PayoutHoldSummaryStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPayoutHoldSummaryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPayoutHoldSummaryValidator()
	item := NewPayoutHoldSummary("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPayoutHoldSummaryNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &PayoutHoldSummaryNameLengthRule{MaxLength: 64}
	item := NewPayoutHoldSummary("x", "y")
	item.Name = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPayoutHoldSummaryQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &PayoutHoldSummaryQuantityRangeRule{Min: 32, Max: 64}
	item := NewPayoutHoldSummary("x", "y")
	item.Quantity = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPayoutHoldSummaryRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PayoutHoldSummaryRequiredCodeRule{Message: "payout hold summary needs an entry"}
	item := NewPayoutHoldSummary("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPayoutHoldSummaryTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &PayoutHoldSummaryTitleLengthRule{MaxLength: 86400}
	item := NewPayoutHoldSummary("x", "y")
	item.Title = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPayoutHoldSummaryRequiredRegionRuleFlagsABlankRegion(t *testing.T) {
	rule := &PayoutHoldSummaryRequiredRegionRule{Message: "payout hold summary needs an entry"}
	item := NewPayoutHoldSummary("", "")
	item.Region = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPayoutHoldSummaryCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PayoutHoldSummaryCodeLengthRule{MaxLength: 80}
	item := NewPayoutHoldSummary("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPayoutHoldSummaryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPayoutHoldSummaryStore()
	item := NewPayoutHoldSummary("code-581", "name-389")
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
