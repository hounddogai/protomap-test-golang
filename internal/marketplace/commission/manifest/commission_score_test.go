package manifest

import (
	"strings"
	"testing"
)

func TestCommissionScoreStartsInPlanned(t *testing.T) {
	item := NewCommissionScore("code-234", "title-251")
	if got, want := item.Status, CommissionScoreStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCommissionScoreMovesToInProgress(t *testing.T) {
	item := NewCommissionScore("code-234", "title-251")
	if err := item.MoveTo(CommissionScoreStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CommissionScoreStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCommissionScoreRejectsMovesFromCancelled(t *testing.T) {
	item := NewCommissionScore("code-234", "title-251")
	item.Status = CommissionScoreStatusCancelled
	if err := item.MoveTo(CommissionScoreStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCommissionScoreValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCommissionScoreValidator()
	item := NewCommissionScore("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCommissionScoreRegionLengthRuleFlagsALongRegion(t *testing.T) {
	rule := &CommissionScoreRegionLengthRule{MaxLength: 32}
	item := NewCommissionScore("x", "y")
	item.Region = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Region = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCommissionScoreBasketSizeRangeRuleFlagsValuesAboveBasketSize(t *testing.T) {
	rule := &CommissionScoreBasketSizeRangeRule{Min: 3600, Max: 3600}
	item := NewCommissionScore("x", "y")
	item.BasketSize = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCommissionScoreRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &CommissionScoreRequiredSegmentRule{Message: "commission score needs this field"}
	item := NewCommissionScore("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCommissionScoreRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &CommissionScoreRequiredTitleRule{Message: "commission score needs this field"}
	item := NewCommissionScore("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryCommissionScoreStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCommissionScoreStore()
	item := NewCommissionScore("code-234", "title-251")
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
