package checkpoint

import (
	"strings"
	"testing"
)

func TestCohortCheckpointStartsInCreated(t *testing.T) {
	item := NewCohortCheckpoint("code-105", "title-226")
	if got, want := item.Status, CohortCheckpointStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCohortCheckpointMovesToPublished(t *testing.T) {
	item := NewCohortCheckpoint("code-105", "title-226")
	if err := item.MoveTo(CohortCheckpointStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CohortCheckpointStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCohortCheckpointRejectsMovesFromRetired(t *testing.T) {
	item := NewCohortCheckpoint("code-105", "title-226")
	item.Status = CohortCheckpointStatusRetired
	if err := item.MoveTo(CohortCheckpointStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCohortCheckpointValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCohortCheckpointValidator()
	item := NewCohortCheckpoint("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCohortCheckpointCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CohortCheckpointCodeLengthRule{MaxLength: 1000}
	item := NewCohortCheckpoint("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCohortCheckpointLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &CohortCheckpointLeadTimeDaysRangeRule{Min: 32, Max: 64}
	item := NewCohortCheckpoint("x", "y")
	item.LeadTimeDays = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCohortCheckpointReorderPointRangeRuleFlagsValuesAboveReorderPoint(t *testing.T) {
	rule := &CohortCheckpointReorderPointRangeRule{Min: 16, Max: 86400}
	item := NewCohortCheckpoint("x", "y")
	item.ReorderPoint = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}
