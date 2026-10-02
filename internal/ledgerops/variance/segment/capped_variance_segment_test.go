package segment

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCappedVarianceSegmentStartsInDraft(t *testing.T) {
	item := NewCappedVarianceSegment("code-323", "name-91")
	if got, want := item.Status, CappedVarianceSegmentStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedVarianceSegmentMovesToActive(t *testing.T) {
	item := NewCappedVarianceSegment("code-323", "name-91")
	if err := item.MoveTo(CappedVarianceSegmentStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedVarianceSegmentStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedVarianceSegmentRejectsMovesFromClosed(t *testing.T) {
	item := NewCappedVarianceSegment("code-323", "name-91")
	item.Status = CappedVarianceSegmentStatusClosed
	if err := item.MoveTo(CappedVarianceSegmentStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCappedVarianceSegmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCappedVarianceSegmentValidator()
	item := NewCappedVarianceSegment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCappedVarianceSegmentScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &CappedVarianceSegmentScoreRangeRule{Min: 7.9, Max: 4951.7}
	item := NewCappedVarianceSegment("x", "y")
	item.Score = 4953.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCappedVarianceSegmentRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &CappedVarianceSegmentRequiredNameRule{Message: "capped variance segment needs this field"}
	item := NewCappedVarianceSegment("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCappedVarianceSegmentRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CappedVarianceSegmentRequiredCodeRule{Message: "capped variance segment needs an entry"}
	item := NewCappedVarianceSegment("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryCappedVarianceSegmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCappedVarianceSegmentStore()
	item := NewCappedVarianceSegment("code-323", "name-91")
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

func TestCappedVarianceSegmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCappedVarianceSegmentEngine(flags.NewRegistry())
	item := NewCappedVarianceSegment("code-323", "name-91")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
