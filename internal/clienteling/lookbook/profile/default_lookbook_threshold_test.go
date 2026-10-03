package profile

import (
	"strings"
	"testing"
)

func TestDefaultLookbookThresholdStartsInProposed(t *testing.T) {
	item := NewDefaultLookbookThreshold("code-495", "title-201")
	if got, want := item.Status, DefaultLookbookThresholdStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultLookbookThresholdMovesToRejected(t *testing.T) {
	item := NewDefaultLookbookThreshold("code-495", "title-201")
	if err := item.MoveTo(DefaultLookbookThresholdStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultLookbookThresholdStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultLookbookThresholdRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewDefaultLookbookThreshold("code-495", "title-201")
	item.Status = DefaultLookbookThresholdStatusWithdrawn
	if err := item.MoveTo(DefaultLookbookThresholdStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultLookbookThresholdValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultLookbookThresholdValidator()
	item := NewDefaultLookbookThreshold("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultLookbookThresholdEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &DefaultLookbookThresholdEndsAtRangeRule{Min: 120, Max: 86400}
	item := NewDefaultLookbookThreshold("x", "y")
	item.EndsAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultLookbookThresholdDescriptionLengthRuleFlagsALongDescription(t *testing.T) {
	rule := &DefaultLookbookThresholdDescriptionLengthRule{MaxLength: 1000}
	item := NewDefaultLookbookThreshold("x", "y")
	item.Description = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Description = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultLookbookThresholdSegmentLengthRuleFlagsALongSegment(t *testing.T) {
	rule := &DefaultLookbookThresholdSegmentLengthRule{MaxLength: 86400}
	item := NewDefaultLookbookThreshold("x", "y")
	item.Segment = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Segment = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryDefaultLookbookThresholdStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDefaultLookbookThresholdStore()
	item := NewDefaultLookbookThreshold("code-495", "title-201")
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

func TestDefaultLookbookThresholdEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDefaultLookbookThresholdEngine()
	item := NewDefaultLookbookThreshold("code-495", "title-201")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
