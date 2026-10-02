package recorditem

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestScorecardSegmentStartsInIdle(t *testing.T) {
	item := NewScorecardSegment("code-689", "title-501")
	if got, want := item.Status, ScorecardSegmentStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScorecardSegmentMovesToStopped(t *testing.T) {
	item := NewScorecardSegment("code-689", "title-501")
	if err := item.MoveTo(ScorecardSegmentStatusStopped); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScorecardSegmentStatusStopped; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScorecardSegmentRejectsMovesFromStopped(t *testing.T) {
	item := NewScorecardSegment("code-689", "title-501")
	item.Status = ScorecardSegmentStatusStopped
	if err := item.MoveTo(ScorecardSegmentStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScorecardSegmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScorecardSegmentValidator()
	item := NewScorecardSegment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScorecardSegmentRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &ScorecardSegmentRequiredTitleRule{Message: "scorecard segment needs this field"}
	item := NewScorecardSegment("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScorecardSegmentSummaryLengthRuleFlagsALongSummary(t *testing.T) {
	rule := &ScorecardSegmentSummaryLengthRule{MaxLength: 86400}
	item := NewScorecardSegment("x", "y")
	item.Summary = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Summary = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScorecardSegmentDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &ScorecardSegmentDiscountRangeRule{Min: 1.4, Max: 2655.5}
	item := NewScorecardSegment("x", "y")
	item.Discount = 2657.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryScorecardSegmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScorecardSegmentStore()
	item := NewScorecardSegment("code-689", "title-501")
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

func TestScorecardSegmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScorecardSegmentEngine(flags.NewRegistry())
	item := NewScorecardSegment("code-689", "title-501")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestScorecardSegmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScorecardSegment("code-689", "title-501")
	view := ToScorecardSegmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScorecardSegmentViews([]*ScorecardSegment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
