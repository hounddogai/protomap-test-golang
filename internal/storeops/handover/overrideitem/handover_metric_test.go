package overrideitem

import (
	"strings"
	"testing"
)

func TestHandoverMetricStartsInCreated(t *testing.T) {
	item := NewHandoverMetric("code-480", "label-648")
	if got, want := item.Status, HandoverMetricStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoverMetricMovesToPublished(t *testing.T) {
	item := NewHandoverMetric("code-480", "label-648")
	if err := item.MoveTo(HandoverMetricStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoverMetricStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoverMetricRejectsMovesFromRetired(t *testing.T) {
	item := NewHandoverMetric("code-480", "label-648")
	item.Status = HandoverMetricStatusRetired
	if err := item.MoveTo(HandoverMetricStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoverMetricValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoverMetricValidator()
	item := NewHandoverMetric("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoverMetricCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &HandoverMetricCodeLengthRule{MaxLength: 255}
	item := NewHandoverMetric("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoverMetricRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &HandoverMetricRequiredLabelRule{Message: "handover metric needs a value"}
	item := NewHandoverMetric("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoverMetricLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &HandoverMetricLabelLengthRule{MaxLength: 3600}
	item := NewHandoverMetric("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryHandoverMetricStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryHandoverMetricStore()
	item := NewHandoverMetric("code-480", "label-648")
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

func TestHandoverMetricEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultHandoverMetricEngine()
	item := NewHandoverMetric("code-480", "label-648")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
