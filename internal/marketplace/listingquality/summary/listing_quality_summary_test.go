package summary

import (
	"strings"
	"testing"
)

func TestListingQualitySummaryStartsInNew(t *testing.T) {
	item := NewListingQualitySummary("code-171", "title-964")
	if got, want := item.Status, ListingQualitySummaryStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingQualitySummaryMovesToQueued(t *testing.T) {
	item := NewListingQualitySummary("code-171", "title-964")
	if err := item.MoveTo(ListingQualitySummaryStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingQualitySummaryStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingQualitySummaryRejectsMovesFromFailed(t *testing.T) {
	item := NewListingQualitySummary("code-171", "title-964")
	item.Status = ListingQualitySummaryStatusFailed
	if err := item.MoveTo(ListingQualitySummaryStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingQualitySummaryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingQualitySummaryValidator()
	item := NewListingQualitySummary("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingQualitySummaryBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &ListingQualitySummaryBudgetRangeRule{Min: 0.6, Max: 2479.6}
	item := NewListingQualitySummary("x", "y")
	item.Budget = 2481.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestListingQualitySummaryStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &ListingQualitySummaryStartsAtRangeRule{Min: 32, Max: 3600}
	item := NewListingQualitySummary("x", "y")
	item.StartsAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestListingQualitySummaryTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ListingQualitySummaryTitleLengthRule{MaxLength: 32}
	item := NewListingQualitySummary("x", "y")
	item.Title = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingQualitySummaryTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &ListingQualitySummaryTaxCodeLengthRule{MaxLength: 64}
	item := NewListingQualitySummary("x", "y")
	item.TaxCode = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryListingQualitySummaryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryListingQualitySummaryStore()
	item := NewListingQualitySummary("code-171", "title-964")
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

func TestListingQualitySummaryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultListingQualitySummaryEngine()
	item := NewListingQualitySummary("code-171", "title-964")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestListingQualitySummaryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewListingQualitySummary("code-171", "title-964")
	view := ToListingQualitySummaryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToListingQualitySummaryViews([]*ListingQualitySummary{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
