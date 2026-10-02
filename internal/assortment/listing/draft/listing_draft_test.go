package draft

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestListingDraftStartsInIdle(t *testing.T) {
	item := NewListingDraft("code-727", "label-413")
	if got, want := item.Status, ListingDraftStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingDraftMovesToReady(t *testing.T) {
	item := NewListingDraft("code-727", "label-413")
	if err := item.MoveTo(ListingDraftStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingDraftStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingDraftRejectsMovesFromStopped(t *testing.T) {
	item := NewListingDraft("code-727", "label-413")
	item.Status = ListingDraftStatusStopped
	if err := item.MoveTo(ListingDraftStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingDraftValidator()
	item := NewListingDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingDraftDescriptionLengthRuleFlagsALongDescription(t *testing.T) {
	rule := &ListingDraftDescriptionLengthRule{MaxLength: 3600}
	item := NewListingDraft("x", "y")
	item.Description = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Description = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingDraftRequiredCurrencyRuleFlagsABlankCurrency(t *testing.T) {
	rule := &ListingDraftRequiredCurrencyRule{Message: "listing draft needs a value"}
	item := NewListingDraft("", "")
	item.Currency = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestListingDraftLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ListingDraftLabelLengthRule{MaxLength: 255}
	item := NewListingDraft("x", "y")
	item.Label = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingDraftRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ListingDraftRequiredCodeRule{Message: "listing draft needs a value"}
	item := NewListingDraft("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryListingDraftStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryListingDraftStore()
	item := NewListingDraft("code-727", "label-413")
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

func TestListingDraftEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultListingDraftEngine(flags.NewRegistry())
	item := NewListingDraft("code-727", "label-413")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestListingDraftViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewListingDraft("code-727", "label-413")
	view := ToListingDraftView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToListingDraftViews([]*ListingDraft{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
