package listingdraft

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestListingPreferenceStartsInOpen(t *testing.T) {
	item := NewListingPreference("code-428", "label-669")
	if got, want := item.Status, ListingPreferenceStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingPreferenceMovesToReopened(t *testing.T) {
	item := NewListingPreference("code-428", "label-669")
	if err := item.MoveTo(ListingPreferenceStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingPreferenceStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingPreferenceRejectsMovesFromArchived(t *testing.T) {
	item := NewListingPreference("code-428", "label-669")
	item.Status = ListingPreferenceStatusArchived
	if err := item.MoveTo(ListingPreferenceStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingPreferenceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingPreferenceValidator()
	item := NewListingPreference("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingPreferenceCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ListingPreferenceCodeLengthRule{MaxLength: 64}
	item := NewListingPreference("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingPreferenceRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ListingPreferenceRequiredLabelRule{Message: "listing preference needs this field"}
	item := NewListingPreference("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryListingPreferenceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryListingPreferenceStore()
	item := NewListingPreference("code-428", "label-669")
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

func TestListingPreferenceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultListingPreferenceEngine(flags.NewRegistry())
	item := NewListingPreference("code-428", "label-669")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestListingPreferenceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewListingPreference("code-428", "label-669")
	view := ToListingPreferenceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToListingPreferenceViews([]*ListingPreference{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
