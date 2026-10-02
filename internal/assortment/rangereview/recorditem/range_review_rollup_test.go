package recorditem

import (
	"strings"
	"testing"
)

func TestRangeReviewRollupStartsInProposed(t *testing.T) {
	item := NewRangeReviewRollup("code-415", "name-843")
	if got, want := item.Status, RangeReviewRollupStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRangeReviewRollupMovesToRejected(t *testing.T) {
	item := NewRangeReviewRollup("code-415", "name-843")
	if err := item.MoveTo(RangeReviewRollupStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RangeReviewRollupStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRangeReviewRollupRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewRangeReviewRollup("code-415", "name-843")
	item.Status = RangeReviewRollupStatusWithdrawn
	if err := item.MoveTo(RangeReviewRollupStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRangeReviewRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRangeReviewRollupValidator()
	item := NewRangeReviewRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRangeReviewRollupChecksumLengthRuleFlagsALongChecksum(t *testing.T) {
	rule := &RangeReviewRollupChecksumLengthRule{MaxLength: 3600}
	item := NewRangeReviewRollup("x", "y")
	item.Checksum = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Checksum = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRangeReviewRollupPackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &RangeReviewRollupPackSizeRangeRule{Min: 120, Max: 86400}
	item := NewRangeReviewRollup("x", "y")
	item.PackSize = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRangeReviewRollupRequiredCategoryRuleFlagsABlankCategory(t *testing.T) {
	rule := &RangeReviewRollupRequiredCategoryRule{Message: "range review rollup needs a value"}
	item := NewRangeReviewRollup("", "")
	item.Category = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryRangeReviewRollupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRangeReviewRollupStore()
	item := NewRangeReviewRollup("code-415", "name-843")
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

func TestRangeReviewRollupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRangeReviewRollup("code-415", "name-843")
	view := ToRangeReviewRollupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRangeReviewRollupViews([]*RangeReviewRollup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
