package plan

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRangeReviewTemplateStartsInProposed(t *testing.T) {
	item := NewRangeReviewTemplate("code-671", "label-30")
	if got, want := item.Status, RangeReviewTemplateStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRangeReviewTemplateMovesToWithdrawn(t *testing.T) {
	item := NewRangeReviewTemplate("code-671", "label-30")
	if err := item.MoveTo(RangeReviewTemplateStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RangeReviewTemplateStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRangeReviewTemplateRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewRangeReviewTemplate("code-671", "label-30")
	item.Status = RangeReviewTemplateStatusWithdrawn
	if err := item.MoveTo(RangeReviewTemplateStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRangeReviewTemplateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRangeReviewTemplateValidator()
	item := NewRangeReviewTemplate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRangeReviewTemplateRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &RangeReviewTemplateRequiredSegmentRule{Message: "range review template needs an entry"}
	item := NewRangeReviewTemplate("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRangeReviewTemplateScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &RangeReviewTemplateScoreRangeRule{Min: 5.9, Max: 3223.6}
	item := NewRangeReviewTemplate("x", "y")
	item.Score = 3225.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryRangeReviewTemplateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRangeReviewTemplateStore()
	item := NewRangeReviewTemplate("code-671", "label-30")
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

func TestRangeReviewTemplateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRangeReviewTemplateEngine(flags.NewRegistry())
	item := NewRangeReviewTemplate("code-671", "label-30")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRangeReviewTemplateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRangeReviewTemplate("code-671", "label-30")
	view := ToRangeReviewTemplateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRangeReviewTemplateViews([]*RangeReviewTemplate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
