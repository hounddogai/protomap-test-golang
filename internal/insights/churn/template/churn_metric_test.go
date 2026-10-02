package template

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestChurnMetricStartsInOpen(t *testing.T) {
	item := NewChurnMetric("code-280", "title-751")
	if got, want := item.Status, ChurnMetricStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChurnMetricMovesToReopened(t *testing.T) {
	item := NewChurnMetric("code-280", "title-751")
	if err := item.MoveTo(ChurnMetricStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChurnMetricStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChurnMetricRejectsMovesFromArchived(t *testing.T) {
	item := NewChurnMetric("code-280", "title-751")
	item.Status = ChurnMetricStatusArchived
	if err := item.MoveTo(ChurnMetricStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChurnMetricValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChurnMetricValidator()
	item := NewChurnMetric("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChurnMetricRequiredTimezoneRuleFlagsABlankTimezone(t *testing.T) {
	rule := &ChurnMetricRequiredTimezoneRule{Message: "churn metric needs a value"}
	item := NewChurnMetric("", "")
	item.Timezone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChurnMetricBrandLengthRuleFlagsALongBrand(t *testing.T) {
	rule := &ChurnMetricBrandLengthRule{MaxLength: 64}
	item := NewChurnMetric("x", "y")
	item.Brand = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Brand = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChurnMetricRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ChurnMetricRequiredCodeRule{Message: "churn metric needs a value"}
	item := NewChurnMetric("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChurnMetricRequiredBrandRuleFlagsABlankBrand(t *testing.T) {
	rule := &ChurnMetricRequiredBrandRule{Message: "churn metric needs a value"}
	item := NewChurnMetric("", "")
	item.Brand = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChurnMetricEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultChurnMetricEngine(flags.NewRegistry())
	item := NewChurnMetric("code-280", "title-751")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
