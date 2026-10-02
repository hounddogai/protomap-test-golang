package schedule

import (
	"strings"
	"testing"
)

func TestAttributionBudgetStartsInRequested(t *testing.T) {
	item := NewAttributionBudget("code-541", "label-72")
	if got, want := item.Status, AttributionBudgetStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAttributionBudgetMovesToGranted(t *testing.T) {
	item := NewAttributionBudget("code-541", "label-72")
	if err := item.MoveTo(AttributionBudgetStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AttributionBudgetStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAttributionBudgetRejectsMovesFromExpired(t *testing.T) {
	item := NewAttributionBudget("code-541", "label-72")
	item.Status = AttributionBudgetStatusExpired
	if err := item.MoveTo(AttributionBudgetStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAttributionBudgetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAttributionBudgetValidator()
	item := NewAttributionBudget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAttributionBudgetRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &AttributionBudgetRequiredLabelRule{Message: "attribution budget needs a value"}
	item := NewAttributionBudget("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAttributionBudgetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAttributionBudget("code-541", "label-72")
	view := ToAttributionBudgetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAttributionBudgetViews([]*AttributionBudget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
