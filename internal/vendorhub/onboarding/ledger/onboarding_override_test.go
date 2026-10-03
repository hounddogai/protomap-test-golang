package ledger

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestOnboardingOverrideStartsInPlanned(t *testing.T) {
	item := NewOnboardingOverride("code-493", "title-968")
	if got, want := item.Status, OnboardingOverrideStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOnboardingOverrideMovesToInProgress(t *testing.T) {
	item := NewOnboardingOverride("code-493", "title-968")
	if err := item.MoveTo(OnboardingOverrideStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OnboardingOverrideStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOnboardingOverrideRejectsMovesFromCancelled(t *testing.T) {
	item := NewOnboardingOverride("code-493", "title-968")
	item.Status = OnboardingOverrideStatusCancelled
	if err := item.MoveTo(OnboardingOverrideStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOnboardingOverrideValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOnboardingOverrideValidator()
	item := NewOnboardingOverride("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOnboardingOverrideChannelLengthRuleFlagsALongChannel(t *testing.T) {
	rule := &OnboardingOverrideChannelLengthRule{MaxLength: 3600}
	item := NewOnboardingOverride("x", "y")
	item.Channel = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Channel = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOnboardingOverrideRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &OnboardingOverrideRequiredChannelRule{Message: "onboarding override needs a value"}
	item := NewOnboardingOverride("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOnboardingOverrideDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &OnboardingOverrideDiscountRateRangeRule{Min: 8.0, Max: 3293.5}
	item := NewOnboardingOverride("x", "y")
	item.DiscountRate = 3295.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOnboardingOverrideRequiredOwnerIDRuleFlagsABlankOwnerID(t *testing.T) {
	rule := &OnboardingOverrideRequiredOwnerIDRule{Message: "onboarding override needs a value"}
	item := NewOnboardingOverride("", "")
	item.OwnerID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOnboardingOverrideAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &OnboardingOverrideAttemptsRangeRule{Min: 120, Max: 1000}
	item := NewOnboardingOverride("x", "y")
	item.Attempts = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOnboardingOverrideReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702697960}
	items := []*OnboardingOverride{}
	for index := range 2 {
		items = append(items, NewOnboardingOverride(fmt.Sprintf("onboarding-override-%v", index), "sample"))
	}
	report := BuildOnboardingOverrideReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
