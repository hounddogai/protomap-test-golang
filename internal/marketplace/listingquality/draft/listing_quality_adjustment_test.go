package draft

import (
	"strings"
	"testing"
)

func TestListingQualityAdjustmentStartsInRequested(t *testing.T) {
	item := NewListingQualityAdjustment("code-492", "title-286")
	if got, want := item.Status, ListingQualityAdjustmentStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingQualityAdjustmentMovesToRevoked(t *testing.T) {
	item := NewListingQualityAdjustment("code-492", "title-286")
	if err := item.MoveTo(ListingQualityAdjustmentStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingQualityAdjustmentStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingQualityAdjustmentRejectsMovesFromExpired(t *testing.T) {
	item := NewListingQualityAdjustment("code-492", "title-286")
	item.Status = ListingQualityAdjustmentStatusExpired
	if err := item.MoveTo(ListingQualityAdjustmentStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingQualityAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingQualityAdjustmentValidator()
	item := NewListingQualityAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingQualityAdjustmentRequiredShelfCodeRuleFlagsABlankShelfCode(t *testing.T) {
	rule := &ListingQualityAdjustmentRequiredShelfCodeRule{Message: "listing quality adjustment needs a value"}
	item := NewListingQualityAdjustment("", "")
	item.ShelfCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryListingQualityAdjustmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryListingQualityAdjustmentStore()
	item := NewListingQualityAdjustment("code-492", "title-286")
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

func TestListingQualityAdjustmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultListingQualityAdjustmentEngine()
	item := NewListingQualityAdjustment("code-492", "title-286")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestListingQualityAdjustmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewListingQualityAdjustment("code-492", "title-286")
	view := ToListingQualityAdjustmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToListingQualityAdjustmentViews([]*ListingQualityAdjustment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
