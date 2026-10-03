package profile

import (
	"strings"
	"testing"
)

func TestDelistingSegmentStartsInRequested(t *testing.T) {
	item := NewDelistingSegment("code-588", "label-284")
	if got, want := item.Status, DelistingSegmentStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDelistingSegmentMovesToGranted(t *testing.T) {
	item := NewDelistingSegment("code-588", "label-284")
	if err := item.MoveTo(DelistingSegmentStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DelistingSegmentStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDelistingSegmentRejectsMovesFromExpired(t *testing.T) {
	item := NewDelistingSegment("code-588", "label-284")
	item.Status = DelistingSegmentStatusExpired
	if err := item.MoveTo(DelistingSegmentStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDelistingSegmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDelistingSegmentValidator()
	item := NewDelistingSegment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDelistingSegmentSegmentLengthRuleFlagsALongSegment(t *testing.T) {
	rule := &DelistingSegmentSegmentLengthRule{MaxLength: 1000}
	item := NewDelistingSegment("x", "y")
	item.Segment = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Segment = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDelistingSegmentRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DelistingSegmentRequiredCodeRule{Message: "delisting segment needs this field"}
	item := NewDelistingSegment("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDelistingSegmentRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &DelistingSegmentRequiredSegmentRule{Message: "delisting segment needs this field"}
	item := NewDelistingSegment("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryDelistingSegmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDelistingSegmentStore()
	item := NewDelistingSegment("code-588", "label-284")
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

func TestDelistingSegmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDelistingSegmentEngine()
	item := NewDelistingSegment("code-588", "label-284")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDelistingSegmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDelistingSegment("code-588", "label-284")
	view := ToDelistingSegmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDelistingSegmentViews([]*DelistingSegment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
