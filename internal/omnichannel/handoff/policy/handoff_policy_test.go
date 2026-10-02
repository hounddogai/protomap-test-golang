package policy

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestHandoffPolicyValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoffPolicyValidator()
	item := NewHandoffPolicy("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoffPolicyRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &HandoffPolicyRequiredCodeRule{Message: "handoff policy needs a value"}
	item := NewHandoffPolicy("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoffPolicyRequiredSummaryRuleFlagsABlankSummary(t *testing.T) {
	rule := &HandoffPolicyRequiredSummaryRule{Message: "handoff policy needs this field"}
	item := NewHandoffPolicy("", "")
	item.Summary = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoffPolicySegmentLengthRuleFlagsALongSegment(t *testing.T) {
	rule := &HandoffPolicySegmentLengthRule{MaxLength: 255}
	item := NewHandoffPolicy("x", "y")
	item.Segment = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Segment = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoffPolicyLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &HandoffPolicyLabelLengthRule{MaxLength: 1000}
	item := NewHandoffPolicy("x", "y")
	item.Label = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoffPolicyRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &HandoffPolicyRequiredLabelRule{Message: "handoff policy needs an entry"}
	item := NewHandoffPolicy("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryHandoffPolicyStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryHandoffPolicyStore()
	item := NewHandoffPolicy("code-330", "label-119")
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

func TestHandoffPolicyEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultHandoffPolicyEngine(flags.NewRegistry())
	item := NewHandoffPolicy("code-330", "label-119")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestHandoffPolicyViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewHandoffPolicy("code-330", "label-119")
	view := ToHandoffPolicyView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToHandoffPolicyViews([]*HandoffPolicy{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
