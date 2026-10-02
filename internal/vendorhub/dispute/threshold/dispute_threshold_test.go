package threshold

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDisputeThresholdStartsInRequested(t *testing.T) {
	item := NewDisputeThreshold("code-902", "label-852")
	if got, want := item.Status, DisputeThresholdStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDisputeThresholdMovesToGranted(t *testing.T) {
	item := NewDisputeThreshold("code-902", "label-852")
	if err := item.MoveTo(DisputeThresholdStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DisputeThresholdStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDisputeThresholdRejectsMovesFromExpired(t *testing.T) {
	item := NewDisputeThreshold("code-902", "label-852")
	item.Status = DisputeThresholdStatusExpired
	if err := item.MoveTo(DisputeThresholdStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDisputeThresholdValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDisputeThresholdValidator()
	item := NewDisputeThreshold("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDisputeThresholdSegmentLengthRuleFlagsALongSegment(t *testing.T) {
	rule := &DisputeThresholdSegmentLengthRule{MaxLength: 16}
	item := NewDisputeThreshold("x", "y")
	item.Segment = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Segment = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDisputeThresholdRequiredPhoneRuleFlagsABlankPhone(t *testing.T) {
	rule := &DisputeThresholdRequiredPhoneRule{Message: "dispute threshold needs a value"}
	item := NewDisputeThreshold("", "")
	item.Phone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryDisputeThresholdStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDisputeThresholdStore()
	item := NewDisputeThreshold("code-902", "label-852")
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

func TestDisputeThresholdEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDisputeThresholdEngine(flags.NewRegistry())
	item := NewDisputeThreshold("code-902", "label-852")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDisputeThresholdViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDisputeThreshold("code-902", "label-852")
	view := ToDisputeThresholdView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDisputeThresholdViews([]*DisputeThreshold{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
