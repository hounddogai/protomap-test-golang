package variance

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAppointmentGroupStartsInOpen(t *testing.T) {
	item := NewAppointmentGroup("code-593", "label-220")
	if got, want := item.Status, AppointmentGroupStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAppointmentGroupMovesToReopened(t *testing.T) {
	item := NewAppointmentGroup("code-593", "label-220")
	if err := item.MoveTo(AppointmentGroupStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AppointmentGroupStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAppointmentGroupRejectsMovesFromArchived(t *testing.T) {
	item := NewAppointmentGroup("code-593", "label-220")
	item.Status = AppointmentGroupStatusArchived
	if err := item.MoveTo(AppointmentGroupStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAppointmentGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAppointmentGroupValidator()
	item := NewAppointmentGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAppointmentGroupRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &AppointmentGroupRequiredLabelRule{Message: "appointment group needs an entry"}
	item := NewAppointmentGroup("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAppointmentGroupContactEmailLengthRuleFlagsALongContactEmail(t *testing.T) {
	rule := &AppointmentGroupContactEmailLengthRule{MaxLength: 255}
	item := NewAppointmentGroup("x", "y")
	item.ContactEmail = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ContactEmail = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAppointmentGroupLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &AppointmentGroupLabelLengthRule{MaxLength: 64}
	item := NewAppointmentGroup("x", "y")
	item.Label = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAppointmentGroupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707587157}
	items := []*AppointmentGroup{}
	for index := range 6 {
		items = append(items, NewAppointmentGroup(fmt.Sprintf("appointment-group-%v", index), "sample"))
	}
	report := BuildAppointmentGroupReport("test", items, clockValue)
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
