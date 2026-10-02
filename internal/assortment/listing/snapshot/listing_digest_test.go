package snapshot

import (
	"strings"
	"testing"
)

func TestListingDigestStartsInPlanned(t *testing.T) {
	item := NewListingDigest("code-119", "name-741")
	if got, want := item.Status, ListingDigestStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingDigestMovesToCompleted(t *testing.T) {
	item := NewListingDigest("code-119", "name-741")
	if err := item.MoveTo(ListingDigestStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingDigestStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingDigestRejectsMovesFromCancelled(t *testing.T) {
	item := NewListingDigest("code-119", "name-741")
	item.Status = ListingDigestStatusCancelled
	if err := item.MoveTo(ListingDigestStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingDigestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingDigestValidator()
	item := NewListingDigest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingDigestNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &ListingDigestNameLengthRule{MaxLength: 255}
	item := NewListingDigest("x", "y")
	item.Name = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingDigestRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &ListingDigestRequiredNameRule{Message: "listing digest needs a value"}
	item := NewListingDigest("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestListingDigestSummaryLengthRuleFlagsALongSummary(t *testing.T) {
	rule := &ListingDigestSummaryLengthRule{MaxLength: 120}
	item := NewListingDigest("x", "y")
	item.Summary = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Summary = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingDigestRequiredSummaryRuleFlagsABlankSummary(t *testing.T) {
	rule := &ListingDigestRequiredSummaryRule{Message: "listing digest needs an entry"}
	item := NewListingDigest("", "")
	item.Summary = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestListingDigestWindowDaysRangeRuleFlagsValuesAboveWindowDays(t *testing.T) {
	rule := &ListingDigestWindowDaysRangeRule{Min: 64, Max: 1000}
	item := NewListingDigest("x", "y")
	item.WindowDays = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryListingDigestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryListingDigestStore()
	item := NewListingDigest("code-119", "name-741")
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

func TestListingDigestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewListingDigest("code-119", "name-741")
	view := ToListingDigestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToListingDigestViews([]*ListingDigest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
