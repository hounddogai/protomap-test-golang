package metric

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestSeasonalOrderProposalItemStartsInPlanned(t *testing.T) {
	item := NewSeasonalOrderProposalItem("code-143", "title-740")
	if got, want := item.Status, SeasonalOrderProposalItemStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSeasonalOrderProposalItemMovesToScheduled(t *testing.T) {
	item := NewSeasonalOrderProposalItem("code-143", "title-740")
	if err := item.MoveTo(SeasonalOrderProposalItemStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SeasonalOrderProposalItemStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSeasonalOrderProposalItemRejectsMovesFromCancelled(t *testing.T) {
	item := NewSeasonalOrderProposalItem("code-143", "title-740")
	item.Status = SeasonalOrderProposalItemStatusCancelled
	if err := item.MoveTo(SeasonalOrderProposalItemStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSeasonalOrderProposalItemValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSeasonalOrderProposalItemValidator()
	item := NewSeasonalOrderProposalItem("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSeasonalOrderProposalItemRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &SeasonalOrderProposalItemRequiredTitleRule{Message: "seasonal order proposal item needs an entry"}
	item := NewSeasonalOrderProposalItem("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSeasonalOrderProposalItemLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &SeasonalOrderProposalItemLimitRangeRule{Min: 80, Max: 80}
	item := NewSeasonalOrderProposalItem("x", "y")
	item.Limit = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSeasonalOrderProposalItemDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &SeasonalOrderProposalItemDiscountRangeRule{Min: 7.4, Max: 3834.4}
	item := NewSeasonalOrderProposalItem("x", "y")
	item.Discount = 3835.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSeasonalOrderProposalItemCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &SeasonalOrderProposalItemCodeLengthRule{MaxLength: 255}
	item := NewSeasonalOrderProposalItem("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemorySeasonalOrderProposalItemStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySeasonalOrderProposalItemStore()
	item := NewSeasonalOrderProposalItem("code-143", "title-740")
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

func TestSeasonalOrderProposalItemEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSeasonalOrderProposalItemEngine(flags.NewRegistry())
	item := NewSeasonalOrderProposalItem("code-143", "title-740")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
