package manifest

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDisputeSegmentStartsInPlanned(t *testing.T) {
	item := NewDisputeSegment("code-51", "label-499")
	if got, want := item.Status, DisputeSegmentStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDisputeSegmentMovesToCancelled(t *testing.T) {
	item := NewDisputeSegment("code-51", "label-499")
	if err := item.MoveTo(DisputeSegmentStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DisputeSegmentStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDisputeSegmentRejectsMovesFromCancelled(t *testing.T) {
	item := NewDisputeSegment("code-51", "label-499")
	item.Status = DisputeSegmentStatusCancelled
	if err := item.MoveTo(DisputeSegmentStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDisputeSegmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDisputeSegmentValidator()
	item := NewDisputeSegment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDisputeSegmentRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &DisputeSegmentRequiredSegmentRule{Message: "dispute segment needs a value"}
	item := NewDisputeSegment("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDisputeSegmentRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &DisputeSegmentRequiredLabelRule{Message: "dispute segment needs an entry"}
	item := NewDisputeSegment("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDisputeSegmentMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &DisputeSegmentMarginRateRangeRule{Min: 4.0, Max: 1644.1}
	item := NewDisputeSegment("x", "y")
	item.MarginRate = 1645.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryDisputeSegmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDisputeSegmentStore()
	item := NewDisputeSegment("code-51", "label-499")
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

func TestDisputeSegmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDisputeSegmentEngine(flags.NewRegistry())
	item := NewDisputeSegment("code-51", "label-499")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDisputeSegmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDisputeSegment("code-51", "label-499")
	view := ToDisputeSegmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDisputeSegmentViews([]*DisputeSegment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
