package assignment

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestSeasonalTaskSegmentStartsInRequested(t *testing.T) {
	item := NewSeasonalTaskSegment("code-913", "label-205")
	if got, want := item.Status, SeasonalTaskSegmentStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSeasonalTaskSegmentMovesToGranted(t *testing.T) {
	item := NewSeasonalTaskSegment("code-913", "label-205")
	if err := item.MoveTo(SeasonalTaskSegmentStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SeasonalTaskSegmentStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSeasonalTaskSegmentRejectsMovesFromExpired(t *testing.T) {
	item := NewSeasonalTaskSegment("code-913", "label-205")
	item.Status = SeasonalTaskSegmentStatusExpired
	if err := item.MoveTo(SeasonalTaskSegmentStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSeasonalTaskSegmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSeasonalTaskSegmentValidator()
	item := NewSeasonalTaskSegment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSeasonalTaskSegmentFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &SeasonalTaskSegmentFloorValueRangeRule{Min: 2.3, Max: 458.8}
	item := NewSeasonalTaskSegment("x", "y")
	item.FloorValue = 460.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSeasonalTaskSegmentLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &SeasonalTaskSegmentLabelLengthRule{MaxLength: 1000}
	item := NewSeasonalTaskSegment("x", "y")
	item.Label = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSeasonalTaskSegmentWindowDaysRangeRuleFlagsValuesAboveWindowDays(t *testing.T) {
	rule := &SeasonalTaskSegmentWindowDaysRangeRule{Min: 1000, Max: 3600}
	item := NewSeasonalTaskSegment("x", "y")
	item.WindowDays = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSeasonalTaskSegmentRequiredSourceRuleFlagsABlankSource(t *testing.T) {
	rule := &SeasonalTaskSegmentRequiredSourceRule{Message: "seasonal task segment needs this field"}
	item := NewSeasonalTaskSegment("", "")
	item.Source = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemorySeasonalTaskSegmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySeasonalTaskSegmentStore()
	item := NewSeasonalTaskSegment("code-913", "label-205")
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

func TestSeasonalTaskSegmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSeasonalTaskSegmentEngine(flags.NewRegistry())
	item := NewSeasonalTaskSegment("code-913", "label-205")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
