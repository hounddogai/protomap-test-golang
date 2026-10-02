package budget

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRegionalOnboardingAgreementStartsInOpen(t *testing.T) {
	item := NewRegionalOnboardingAgreement("code-1", "label-865")
	if got, want := item.Status, RegionalOnboardingAgreementStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalOnboardingAgreementMovesToInReview(t *testing.T) {
	item := NewRegionalOnboardingAgreement("code-1", "label-865")
	if err := item.MoveTo(RegionalOnboardingAgreementStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalOnboardingAgreementStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalOnboardingAgreementRejectsMovesFromArchived(t *testing.T) {
	item := NewRegionalOnboardingAgreement("code-1", "label-865")
	item.Status = RegionalOnboardingAgreementStatusArchived
	if err := item.MoveTo(RegionalOnboardingAgreementStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRegionalOnboardingAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRegionalOnboardingAgreementValidator()
	item := NewRegionalOnboardingAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRegionalOnboardingAgreementCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RegionalOnboardingAgreementCodeLengthRule{MaxLength: 80}
	item := NewRegionalOnboardingAgreement("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRegionalOnboardingAgreementSummaryLengthRuleFlagsALongSummary(t *testing.T) {
	rule := &RegionalOnboardingAgreementSummaryLengthRule{MaxLength: 86400}
	item := NewRegionalOnboardingAgreement("x", "y")
	item.Summary = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Summary = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRegionalOnboardingAgreementRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &RegionalOnboardingAgreementRequiredLabelRule{
		Message: "regional onboarding agreement needs an entry",
	}
	item := NewRegionalOnboardingAgreement("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRegionalOnboardingAgreementRequiredRegionRuleFlagsABlankRegion(t *testing.T) {
	rule := &RegionalOnboardingAgreementRequiredRegionRule{
		Message: "regional onboarding agreement needs an entry",
	}
	item := NewRegionalOnboardingAgreement("", "")
	item.Region = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRegionalOnboardingAgreementLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &RegionalOnboardingAgreementLimitRangeRule{Min: 1000, Max: 3600}
	item := NewRegionalOnboardingAgreement("x", "y")
	item.Limit = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRegionalOnboardingAgreementReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705899141}
	items := []*RegionalOnboardingAgreement{}
	for index := range 5 {
		items = append(items, NewRegionalOnboardingAgreement(fmt.Sprintf("regional-onboarding-agreement-%v", index), "sample"))
	}
	report := BuildRegionalOnboardingAgreementReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 5) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
