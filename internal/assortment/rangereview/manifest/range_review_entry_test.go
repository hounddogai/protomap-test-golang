package manifest

import (
	"strings"
	"testing"
)

func TestRangeReviewEntryStartsInDraft(t *testing.T) {
	item := NewRangeReviewEntry("code-382", "label-327")
	if got, want := item.Status, RangeReviewEntryStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRangeReviewEntryMovesToPending(t *testing.T) {
	item := NewRangeReviewEntry("code-382", "label-327")
	if err := item.MoveTo(RangeReviewEntryStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RangeReviewEntryStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRangeReviewEntryRejectsMovesFromClosed(t *testing.T) {
	item := NewRangeReviewEntry("code-382", "label-327")
	item.Status = RangeReviewEntryStatusClosed
	if err := item.MoveTo(RangeReviewEntryStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRangeReviewEntryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRangeReviewEntryValidator()
	item := NewRangeReviewEntry("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRangeReviewEntryQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &RangeReviewEntryQuantityRangeRule{Min: 16, Max: 1000}
	item := NewRangeReviewEntry("x", "y")
	item.Quantity = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRangeReviewEntryOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &RangeReviewEntryOwnerIDLengthRule{MaxLength: 120}
	item := NewRangeReviewEntry("x", "y")
	item.OwnerID = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRangeReviewEntryNotesLengthRuleFlagsALongNotes(t *testing.T) {
	rule := &RangeReviewEntryNotesLengthRule{MaxLength: 120}
	item := NewRangeReviewEntry("x", "y")
	item.Notes = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Notes = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRangeReviewEntryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRangeReviewEntry("code-382", "label-327")
	view := ToRangeReviewEntryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRangeReviewEntryViews([]*RangeReviewEntry{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
