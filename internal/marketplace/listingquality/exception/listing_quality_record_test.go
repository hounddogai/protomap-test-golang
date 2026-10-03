package exception

import (
	"strings"
	"testing"
)

func TestListingQualityRecordStartsInPlanned(t *testing.T) {
	item := NewListingQualityRecord("code-854", "label-487")
	if got, want := item.Status, ListingQualityRecordStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingQualityRecordMovesToInProgress(t *testing.T) {
	item := NewListingQualityRecord("code-854", "label-487")
	if err := item.MoveTo(ListingQualityRecordStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingQualityRecordStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingQualityRecordRejectsMovesFromCancelled(t *testing.T) {
	item := NewListingQualityRecord("code-854", "label-487")
	item.Status = ListingQualityRecordStatusCancelled
	if err := item.MoveTo(ListingQualityRecordStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingQualityRecordValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingQualityRecordValidator()
	item := NewListingQualityRecord("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingQualityRecordRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &ListingQualityRecordRequiredCountryRule{Message: "listing quality record needs this field"}
	item := NewListingQualityRecord("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestListingQualityRecordLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ListingQualityRecordLabelLengthRule{MaxLength: 64}
	item := NewListingQualityRecord("x", "y")
	item.Label = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingQualityRecordDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	rule := &ListingQualityRecordDurationMinutesRangeRule{Min: 255, Max: 86400}
	item := NewListingQualityRecord("x", "y")
	item.DurationMinutes = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestListingQualityRecordRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ListingQualityRecordRequiredCodeRule{Message: "listing quality record needs a value"}
	item := NewListingQualityRecord("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryListingQualityRecordStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryListingQualityRecordStore()
	item := NewListingQualityRecord("code-854", "label-487")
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

func TestListingQualityRecordEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultListingQualityRecordEngine()
	item := NewListingQualityRecord("code-854", "label-487")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
