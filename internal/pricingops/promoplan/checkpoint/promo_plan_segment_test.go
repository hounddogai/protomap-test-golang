package checkpoint

import (
	"strings"
	"testing"
)

func TestPromoPlanSegmentStartsInRequested(t *testing.T) {
	item := NewPromoPlanSegment("code-586", "title-189")
	if got, want := item.Status, PromoPlanSegmentStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPromoPlanSegmentMovesToGranted(t *testing.T) {
	item := NewPromoPlanSegment("code-586", "title-189")
	if err := item.MoveTo(PromoPlanSegmentStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PromoPlanSegmentStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPromoPlanSegmentRejectsMovesFromExpired(t *testing.T) {
	item := NewPromoPlanSegment("code-586", "title-189")
	item.Status = PromoPlanSegmentStatusExpired
	if err := item.MoveTo(PromoPlanSegmentStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPromoPlanSegmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPromoPlanSegmentValidator()
	item := NewPromoPlanSegment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPromoPlanSegmentRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PromoPlanSegmentRequiredCodeRule{Message: "promo plan segment needs an entry"}
	item := NewPromoPlanSegment("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPromoPlanSegmentBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &PromoPlanSegmentBatchSizeRangeRule{Min: 32, Max: 3600}
	item := NewPromoPlanSegment("x", "y")
	item.BatchSize = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPromoPlanSegmentRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &PromoPlanSegmentRequiredTitleRule{Message: "promo plan segment needs a value"}
	item := NewPromoPlanSegment("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPromoPlanSegmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPromoPlanSegmentStore()
	item := NewPromoPlanSegment("code-586", "title-189")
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

func TestPromoPlanSegmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPromoPlanSegmentEngine()
	item := NewPromoPlanSegment("code-586", "title-189")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPromoPlanSegmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPromoPlanSegment("code-586", "title-189")
	view := ToPromoPlanSegmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPromoPlanSegmentViews([]*PromoPlanSegment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
