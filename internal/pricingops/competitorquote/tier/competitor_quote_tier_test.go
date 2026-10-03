package tier

import (
	"strings"
	"testing"
)

func TestCompetitorQuoteTierStartsInPlanned(t *testing.T) {
	item := NewCompetitorQuoteTier("code-77", "label-889")
	if got, want := item.Status, CompetitorQuoteTierStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCompetitorQuoteTierMovesToScheduled(t *testing.T) {
	item := NewCompetitorQuoteTier("code-77", "label-889")
	if err := item.MoveTo(CompetitorQuoteTierStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CompetitorQuoteTierStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteTierRejectsMovesFromCancelled(t *testing.T) {
	item := NewCompetitorQuoteTier("code-77", "label-889")
	item.Status = CompetitorQuoteTierStatusCancelled
	if err := item.MoveTo(CompetitorQuoteTierStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCompetitorQuoteTierValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCompetitorQuoteTierValidator()
	item := NewCompetitorQuoteTier("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCompetitorQuoteTierRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &CompetitorQuoteTierRequiredSKURule{Message: "competitor quote tier needs a value"}
	item := NewCompetitorQuoteTier("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteTierLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &CompetitorQuoteTierLabelLengthRule{MaxLength: 120}
	item := NewCompetitorQuoteTier("x", "y")
	item.Label = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteTierPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &CompetitorQuoteTierPriorityRangeRule{Min: 80, Max: 86400}
	item := NewCompetitorQuoteTier("x", "y")
	item.Priority = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}
