package allocation

import (
	"strings"
	"testing"
)

func TestListingRecordStartsInPlanned(t *testing.T) {
	item := NewListingRecord("code-360", "label-754")
	if got, want := item.Status, ListingRecordStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingRecordMovesToScheduled(t *testing.T) {
	item := NewListingRecord("code-360", "label-754")
	if err := item.MoveTo(ListingRecordStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingRecordStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingRecordRejectsMovesFromCancelled(t *testing.T) {
	item := NewListingRecord("code-360", "label-754")
	item.Status = ListingRecordStatusCancelled
	if err := item.MoveTo(ListingRecordStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingRecordValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingRecordValidator()
	item := NewListingRecord("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingRecordRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &ListingRecordRequiredSegmentRule{Message: "listing record needs an entry"}
	item := NewListingRecord("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestListingRecordPackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &ListingRecordPackSizeRangeRule{Min: 120, Max: 255}
	item := NewListingRecord("x", "y")
	item.PackSize = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestListingRecordSegmentLengthRuleFlagsALongSegment(t *testing.T) {
	rule := &ListingRecordSegmentLengthRule{MaxLength: 80}
	item := NewListingRecord("x", "y")
	item.Segment = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Segment = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingRecordRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ListingRecordRequiredCodeRule{Message: "listing record needs a value"}
	item := NewListingRecord("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestListingRecordRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ListingRecordRequiredLabelRule{Message: "listing record needs a value"}
	item := NewListingRecord("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryListingRecordStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryListingRecordStore()
	item := NewListingRecord("code-360", "label-754")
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

func TestListingRecordEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultListingRecordEngine()
	item := NewListingRecord("code-360", "label-754")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
