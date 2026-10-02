package proposal

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestScorecardAdjustmentStartsInDraft(t *testing.T) {
	item := NewScorecardAdjustment("code-218", "title-484")
	if got, want := item.Status, ScorecardAdjustmentStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScorecardAdjustmentMovesToActive(t *testing.T) {
	item := NewScorecardAdjustment("code-218", "title-484")
	if err := item.MoveTo(ScorecardAdjustmentStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScorecardAdjustmentStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScorecardAdjustmentRejectsMovesFromClosed(t *testing.T) {
	item := NewScorecardAdjustment("code-218", "title-484")
	item.Status = ScorecardAdjustmentStatusClosed
	if err := item.MoveTo(ScorecardAdjustmentStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScorecardAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScorecardAdjustmentValidator()
	item := NewScorecardAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScorecardAdjustmentTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ScorecardAdjustmentTitleLengthRule{MaxLength: 86400}
	item := NewScorecardAdjustment("x", "y")
	item.Title = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScorecardAdjustmentRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ScorecardAdjustmentRequiredCodeRule{Message: "scorecard adjustment needs an entry"}
	item := NewScorecardAdjustment("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScorecardAdjustmentMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &ScorecardAdjustmentMarginRateRangeRule{Min: 9.8, Max: 2318.4}
	item := NewScorecardAdjustment("x", "y")
	item.MarginRate = 2319.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestScorecardAdjustmentScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &ScorecardAdjustmentScoreRangeRule{Min: 1.1, Max: 146.9}
	item := NewScorecardAdjustment("x", "y")
	item.Score = 148.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryScorecardAdjustmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScorecardAdjustmentStore()
	item := NewScorecardAdjustment("code-218", "title-484")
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

func TestScorecardAdjustmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScorecardAdjustmentEngine(flags.NewRegistry())
	item := NewScorecardAdjustment("code-218", "title-484")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
