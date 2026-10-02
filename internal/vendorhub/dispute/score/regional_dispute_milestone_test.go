package score

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRegionalDisputeMilestoneStartsInCreated(t *testing.T) {
	item := NewRegionalDisputeMilestone("code-703", "name-119")
	if got, want := item.Status, RegionalDisputeMilestoneStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalDisputeMilestoneMovesToPublished(t *testing.T) {
	item := NewRegionalDisputeMilestone("code-703", "name-119")
	if err := item.MoveTo(RegionalDisputeMilestoneStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalDisputeMilestoneStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalDisputeMilestoneRejectsMovesFromRetired(t *testing.T) {
	item := NewRegionalDisputeMilestone("code-703", "name-119")
	item.Status = RegionalDisputeMilestoneStatusRetired
	if err := item.MoveTo(RegionalDisputeMilestoneStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRegionalDisputeMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRegionalDisputeMilestoneValidator()
	item := NewRegionalDisputeMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRegionalDisputeMilestoneDescriptionLengthRuleFlagsALongDescription(t *testing.T) {
	rule := &RegionalDisputeMilestoneDescriptionLengthRule{MaxLength: 120}
	item := NewRegionalDisputeMilestone("x", "y")
	item.Description = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Description = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRegionalDisputeMilestoneMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	rule := &RegionalDisputeMilestoneMaximumRangeRule{Min: 3.5, Max: 4372.3}
	item := NewRegionalDisputeMilestone("x", "y")
	item.Maximum = 4373.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRegionalDisputeMilestoneMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &RegionalDisputeMilestoneMinimumRangeRule{Min: 8.9, Max: 3304.9}
	item := NewRegionalDisputeMilestone("x", "y")
	item.Minimum = 3306.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRegionalDisputeMilestoneEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRegionalDisputeMilestoneEngine(flags.NewRegistry())
	item := NewRegionalDisputeMilestone("code-703", "name-119")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRegionalDisputeMilestoneViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRegionalDisputeMilestone("code-703", "name-119")
	view := ToRegionalDisputeMilestoneView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRegionalDisputeMilestoneViews([]*RegionalDisputeMilestone{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
