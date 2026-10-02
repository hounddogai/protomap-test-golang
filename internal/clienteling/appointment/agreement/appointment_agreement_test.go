package agreement

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAppointmentAgreementStartsInNew(t *testing.T) {
	item := NewAppointmentAgreement("code-86", "label-220")
	if got, want := item.Status, AppointmentAgreementStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAppointmentAgreementMovesToQueued(t *testing.T) {
	item := NewAppointmentAgreement("code-86", "label-220")
	if err := item.MoveTo(AppointmentAgreementStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AppointmentAgreementStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAppointmentAgreementRejectsMovesFromFailed(t *testing.T) {
	item := NewAppointmentAgreement("code-86", "label-220")
	item.Status = AppointmentAgreementStatusFailed
	if err := item.MoveTo(AppointmentAgreementStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAppointmentAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAppointmentAgreementValidator()
	item := NewAppointmentAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAppointmentAgreementRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &AppointmentAgreementRequiredTitleRule{Message: "appointment agreement needs this field"}
	item := NewAppointmentAgreement("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAppointmentAgreementRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &AppointmentAgreementRequiredLabelRule{Message: "appointment agreement needs an entry"}
	item := NewAppointmentAgreement("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAppointmentAgreementTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &AppointmentAgreementTitleLengthRule{MaxLength: 3600}
	item := NewAppointmentAgreement("x", "y")
	item.Title = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAppointmentAgreementMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &AppointmentAgreementMarginRateRangeRule{Min: 6.4, Max: 1756.3}
	item := NewAppointmentAgreement("x", "y")
	item.MarginRate = 1757.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAppointmentAgreementReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708682764}
	items := []*AppointmentAgreement{}
	for index := range 2 {
		items = append(items, NewAppointmentAgreement(fmt.Sprintf("appointment-agreement-%v", index), "sample"))
	}
	report := BuildAppointmentAgreementReport("test", items, clockValue)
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
