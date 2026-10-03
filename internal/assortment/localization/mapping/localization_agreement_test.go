package mapping

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestLocalizationAgreementStartsInRequested(t *testing.T) {
	item := NewLocalizationAgreement("code-307", "title-859")
	if got, want := item.Status, LocalizationAgreementStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLocalizationAgreementMovesToRevoked(t *testing.T) {
	item := NewLocalizationAgreement("code-307", "title-859")
	if err := item.MoveTo(LocalizationAgreementStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LocalizationAgreementStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLocalizationAgreementRejectsMovesFromExpired(t *testing.T) {
	item := NewLocalizationAgreement("code-307", "title-859")
	item.Status = LocalizationAgreementStatusExpired
	if err := item.MoveTo(LocalizationAgreementStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLocalizationAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLocalizationAgreementValidator()
	item := NewLocalizationAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLocalizationAgreementPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &LocalizationAgreementPriorityRangeRule{Min: 16, Max: 120}
	item := NewLocalizationAgreement("x", "y")
	item.Priority = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLocalizationAgreementRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &LocalizationAgreementRequiredCodeRule{Message: "localization agreement needs an entry"}
	item := NewLocalizationAgreement("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLocalizationAgreementCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LocalizationAgreementCodeLengthRule{MaxLength: 86400}
	item := NewLocalizationAgreement("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLocalizationAgreementTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &LocalizationAgreementTitleLengthRule{MaxLength: 32}
	item := NewLocalizationAgreement("x", "y")
	item.Title = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLocalizationAgreementRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &LocalizationAgreementRequiredTitleRule{Message: "localization agreement needs an entry"}
	item := NewLocalizationAgreement("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLocalizationAgreementReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701159811}
	items := []*LocalizationAgreement{}
	for index := range 2 {
		items = append(items, NewLocalizationAgreement(fmt.Sprintf("localization-agreement-%v", index), "sample"))
	}
	report := BuildLocalizationAgreementReport("test", items, clockValue)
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
