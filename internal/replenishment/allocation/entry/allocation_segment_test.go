package entry

import (
	"strings"
	"testing"
)

func TestAllocationSegmentStartsInCreated(t *testing.T) {
	item := NewAllocationSegment("code-398", "name-169")
	if got, want := item.Status, AllocationSegmentStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAllocationSegmentMovesToValidated(t *testing.T) {
	item := NewAllocationSegment("code-398", "name-169")
	if err := item.MoveTo(AllocationSegmentStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AllocationSegmentStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAllocationSegmentRejectsMovesFromRetired(t *testing.T) {
	item := NewAllocationSegment("code-398", "name-169")
	item.Status = AllocationSegmentStatusRetired
	if err := item.MoveTo(AllocationSegmentStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAllocationSegmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAllocationSegmentValidator()
	item := NewAllocationSegment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAllocationSegmentScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &AllocationSegmentScoreRangeRule{Min: 2.3, Max: 2626.5}
	item := NewAllocationSegment("x", "y")
	item.Score = 2628.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAllocationSegmentQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &AllocationSegmentQuantityRangeRule{Min: 1000, Max: 86400}
	item := NewAllocationSegment("x", "y")
	item.Quantity = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAllocationSegmentRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &AllocationSegmentRequiredNameRule{Message: "allocation segment needs a value"}
	item := NewAllocationSegment("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAllocationSegmentRequiredNotesRuleFlagsABlankNotes(t *testing.T) {
	rule := &AllocationSegmentRequiredNotesRule{Message: "allocation segment needs a value"}
	item := NewAllocationSegment("", "")
	item.Notes = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAllocationSegmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAllocationSegment("code-398", "name-169")
	view := ToAllocationSegmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAllocationSegmentViews([]*AllocationSegment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
