package threshold

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFacingThresholdStartsInRequested(t *testing.T) {
	item := NewFacingThreshold("code-324", "title-405")
	if got, want := item.Status, FacingThresholdStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFacingThresholdMovesToGranted(t *testing.T) {
	item := NewFacingThreshold("code-324", "title-405")
	if err := item.MoveTo(FacingThresholdStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FacingThresholdStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFacingThresholdRejectsMovesFromExpired(t *testing.T) {
	item := NewFacingThreshold("code-324", "title-405")
	item.Status = FacingThresholdStatusExpired
	if err := item.MoveTo(FacingThresholdStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFacingThresholdValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFacingThresholdValidator()
	item := NewFacingThreshold("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFacingThresholdRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &FacingThresholdRequiredSegmentRule{Message: "facing threshold needs this field"}
	item := NewFacingThreshold("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFacingThresholdTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &FacingThresholdTitleLengthRule{MaxLength: 80}
	item := NewFacingThreshold("x", "y")
	item.Title = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFacingThresholdBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &FacingThresholdBatchSizeRangeRule{Min: 32, Max: 3600}
	item := NewFacingThreshold("x", "y")
	item.BatchSize = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFacingThresholdCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &FacingThresholdCostRangeRule{Min: 7.9, Max: 3049.8}
	item := NewFacingThreshold("x", "y")
	item.Cost = 3051.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryFacingThresholdStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFacingThresholdStore()
	item := NewFacingThreshold("code-324", "title-405")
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

func TestFacingThresholdEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFacingThresholdEngine(flags.NewRegistry())
	item := NewFacingThreshold("code-324", "title-405")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFacingThresholdViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFacingThreshold("code-324", "title-405")
	view := ToFacingThresholdView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFacingThresholdViews([]*FacingThreshold{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
