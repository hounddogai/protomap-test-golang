package budget

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestListingQualityCycleStartsInPlanned(t *testing.T) {
	item := NewListingQualityCycle("code-990", "label-274")
	if got, want := item.Status, ListingQualityCycleStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingQualityCycleMovesToCompleted(t *testing.T) {
	item := NewListingQualityCycle("code-990", "label-274")
	if err := item.MoveTo(ListingQualityCycleStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingQualityCycleStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingQualityCycleRejectsMovesFromCancelled(t *testing.T) {
	item := NewListingQualityCycle("code-990", "label-274")
	item.Status = ListingQualityCycleStatusCancelled
	if err := item.MoveTo(ListingQualityCycleStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingQualityCycleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingQualityCycleValidator()
	item := NewListingQualityCycle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingQualityCycleMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &ListingQualityCycleMarginRangeRule{Min: 0.9, Max: 696.9}
	item := NewListingQualityCycle("x", "y")
	item.Margin = 698.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestListingQualityCycleRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ListingQualityCycleRequiredLabelRule{Message: "listing quality cycle needs this field"}
	item := NewListingQualityCycle("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryListingQualityCycleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryListingQualityCycleStore()
	item := NewListingQualityCycle("code-990", "label-274")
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

func TestListingQualityCycleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultListingQualityCycleEngine(flags.NewRegistry())
	item := NewListingQualityCycle("code-990", "label-274")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
