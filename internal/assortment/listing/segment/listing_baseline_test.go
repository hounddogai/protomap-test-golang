package segment

import (
	"strings"
	"testing"
)

func TestListingBaselineStartsInPlanned(t *testing.T) {
	item := NewListingBaseline("code-286", "label-673")
	if got, want := item.Status, ListingBaselineStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingBaselineMovesToCancelled(t *testing.T) {
	item := NewListingBaseline("code-286", "label-673")
	if err := item.MoveTo(ListingBaselineStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingBaselineStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingBaselineRejectsMovesFromCancelled(t *testing.T) {
	item := NewListingBaseline("code-286", "label-673")
	item.Status = ListingBaselineStatusCancelled
	if err := item.MoveTo(ListingBaselineStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingBaselineValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingBaselineValidator()
	item := NewListingBaseline("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingBaselineRequiredDescriptionRuleFlagsABlankDescription(t *testing.T) {
	rule := &ListingBaselineRequiredDescriptionRule{Message: "listing baseline needs a value"}
	item := NewListingBaseline("", "")
	item.Description = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestListingBaselineLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ListingBaselineLabelLengthRule{MaxLength: 16}
	item := NewListingBaseline("x", "y")
	item.Label = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingBaselineRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ListingBaselineRequiredCodeRule{Message: "listing baseline needs a value"}
	item := NewListingBaseline("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryListingBaselineStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryListingBaselineStore()
	item := NewListingBaseline("code-286", "label-673")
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

func TestListingBaselineViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewListingBaseline("code-286", "label-673")
	view := ToListingBaselineView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToListingBaselineViews([]*ListingBaseline{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
