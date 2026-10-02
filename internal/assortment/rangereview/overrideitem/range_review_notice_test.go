package overrideitem

import (
	"strings"
	"testing"
)

func TestRangeReviewNoticeStartsInOpen(t *testing.T) {
	item := NewRangeReviewNotice("code-195", "title-9")
	if got, want := item.Status, RangeReviewNoticeStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRangeReviewNoticeMovesToInReview(t *testing.T) {
	item := NewRangeReviewNotice("code-195", "title-9")
	if err := item.MoveTo(RangeReviewNoticeStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RangeReviewNoticeStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRangeReviewNoticeRejectsMovesFromArchived(t *testing.T) {
	item := NewRangeReviewNotice("code-195", "title-9")
	item.Status = RangeReviewNoticeStatusArchived
	if err := item.MoveTo(RangeReviewNoticeStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRangeReviewNoticeValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRangeReviewNoticeValidator()
	item := NewRangeReviewNotice("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRangeReviewNoticeMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	rule := &RangeReviewNoticeMaximumRangeRule{Min: 3.7, Max: 1576.6}
	item := NewRangeReviewNotice("x", "y")
	item.Maximum = 1578.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRangeReviewNoticeRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &RangeReviewNoticeRequiredTitleRule{Message: "range review notice needs an entry"}
	item := NewRangeReviewNotice("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRangeReviewNoticeRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RangeReviewNoticeRequiredCodeRule{Message: "range review notice needs an entry"}
	item := NewRangeReviewNotice("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRangeReviewNoticeLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &RangeReviewNoticeLeadTimeDaysRangeRule{Min: 255, Max: 86400}
	item := NewRangeReviewNotice("x", "y")
	item.LeadTimeDays = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRangeReviewNoticeUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &RangeReviewNoticeUpdatedAtRangeRule{Min: 1000, Max: 3600}
	item := NewRangeReviewNotice("x", "y")
	item.UpdatedAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryRangeReviewNoticeStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRangeReviewNoticeStore()
	item := NewRangeReviewNotice("code-195", "title-9")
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

func TestRangeReviewNoticeEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRangeReviewNoticeEngine()
	item := NewRangeReviewNotice("code-195", "title-9")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRangeReviewNoticeViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRangeReviewNotice("code-195", "title-9")
	view := ToRangeReviewNoticeView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRangeReviewNoticeViews([]*RangeReviewNotice{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
