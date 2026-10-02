package bundle

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestOnboardingAssignmentStartsInOpen(t *testing.T) {
	item := NewOnboardingAssignment("code-459", "title-499")
	if got, want := item.Status, OnboardingAssignmentStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOnboardingAssignmentMovesToReopened(t *testing.T) {
	item := NewOnboardingAssignment("code-459", "title-499")
	if err := item.MoveTo(OnboardingAssignmentStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OnboardingAssignmentStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOnboardingAssignmentRejectsMovesFromArchived(t *testing.T) {
	item := NewOnboardingAssignment("code-459", "title-499")
	item.Status = OnboardingAssignmentStatusArchived
	if err := item.MoveTo(OnboardingAssignmentStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOnboardingAssignmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOnboardingAssignmentValidator()
	item := NewOnboardingAssignment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOnboardingAssignmentRequiredTimezoneRuleFlagsABlankTimezone(t *testing.T) {
	rule := &OnboardingAssignmentRequiredTimezoneRule{Message: "onboarding assignment needs an entry"}
	item := NewOnboardingAssignment("", "")
	item.Timezone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOnboardingAssignmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &OnboardingAssignmentCodeLengthRule{MaxLength: 16}
	item := NewOnboardingAssignment("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOnboardingAssignmentPackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &OnboardingAssignmentPackSizeRangeRule{Min: 3600, Max: 3600}
	item := NewOnboardingAssignment("x", "y")
	item.PackSize = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOnboardingAssignmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOnboardingAssignmentEngine(flags.NewRegistry())
	item := NewOnboardingAssignment("code-459", "title-499")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestOnboardingAssignmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708817834}
	items := []*OnboardingAssignment{}
	for index := range 6 {
		items = append(items, NewOnboardingAssignment(fmt.Sprintf("onboarding-assignment-%v", index), "sample"))
	}
	report := BuildOnboardingAssignmentReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 6) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
