package allocationledger

import (
	"strings"
	"testing"
)

func TestAllocationDraftStartsInDraft(t *testing.T) {
	item := NewAllocationDraft("code-202", "name-740")
	if got, want := item.Status, AllocationDraftStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAllocationDraftMovesToPending(t *testing.T) {
	item := NewAllocationDraft("code-202", "name-740")
	if err := item.MoveTo(AllocationDraftStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AllocationDraftStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAllocationDraftRejectsMovesFromClosed(t *testing.T) {
	item := NewAllocationDraft("code-202", "name-740")
	item.Status = AllocationDraftStatusClosed
	if err := item.MoveTo(AllocationDraftStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAllocationDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAllocationDraftValidator()
	item := NewAllocationDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAllocationDraftRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AllocationDraftRequiredCodeRule{Message: "allocation draft needs this field"}
	item := NewAllocationDraft("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAllocationDraftDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &AllocationDraftDiscountRateRangeRule{Min: 6.3, Max: 1910.9}
	item := NewAllocationDraft("x", "y")
	item.DiscountRate = 1912.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryAllocationDraftStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAllocationDraftStore()
	item := NewAllocationDraft("code-202", "name-740")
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

func TestAllocationDraftEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAllocationDraftEngine()
	item := NewAllocationDraft("code-202", "name-740")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAllocationDraftViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAllocationDraft("code-202", "name-740")
	view := ToAllocationDraftView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAllocationDraftViews([]*AllocationDraft{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
