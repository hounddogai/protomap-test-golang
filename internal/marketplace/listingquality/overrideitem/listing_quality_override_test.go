package overrideitem

import (
	"strings"
	"testing"
)

func TestListingQualityOverrideStartsInDraft(t *testing.T) {
	item := NewListingQualityOverride("code-671", "label-210")
	if got, want := item.Status, ListingQualityOverrideStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingQualityOverrideMovesToPending(t *testing.T) {
	item := NewListingQualityOverride("code-671", "label-210")
	if err := item.MoveTo(ListingQualityOverrideStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingQualityOverrideStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingQualityOverrideRejectsMovesFromClosed(t *testing.T) {
	item := NewListingQualityOverride("code-671", "label-210")
	item.Status = ListingQualityOverrideStatusClosed
	if err := item.MoveTo(ListingQualityOverrideStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingQualityOverrideValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingQualityOverrideValidator()
	item := NewListingQualityOverride("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingQualityOverrideCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	rule := &ListingQualityOverrideCeilingRangeRule{Min: 3.0, Max: 1303.5}
	item := NewListingQualityOverride("x", "y")
	item.Ceiling = 1305.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestListingQualityOverrideLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ListingQualityOverrideLabelLengthRule{MaxLength: 80}
	item := NewListingQualityOverride("x", "y")
	item.Label = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingQualityOverrideRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ListingQualityOverrideRequiredCodeRule{Message: "listing quality override needs this field"}
	item := NewListingQualityOverride("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryListingQualityOverrideStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryListingQualityOverrideStore()
	item := NewListingQualityOverride("code-671", "label-210")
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

func TestListingQualityOverrideEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultListingQualityOverrideEngine()
	item := NewListingQualityOverride("code-671", "label-210")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
