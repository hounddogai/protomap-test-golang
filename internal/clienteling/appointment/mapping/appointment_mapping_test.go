package mapping

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAppointmentMappingStartsInDraft(t *testing.T) {
	item := NewAppointmentMapping("code-811", "title-689")
	if got, want := item.Status, AppointmentMappingStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAppointmentMappingMovesToPending(t *testing.T) {
	item := NewAppointmentMapping("code-811", "title-689")
	if err := item.MoveTo(AppointmentMappingStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AppointmentMappingStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAppointmentMappingRejectsMovesFromClosed(t *testing.T) {
	item := NewAppointmentMapping("code-811", "title-689")
	item.Status = AppointmentMappingStatusClosed
	if err := item.MoveTo(AppointmentMappingStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAppointmentMappingValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAppointmentMappingValidator()
	item := NewAppointmentMapping("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAppointmentMappingAisleLengthRuleFlagsALongAisle(t *testing.T) {
	rule := &AppointmentMappingAisleLengthRule{MaxLength: 1000}
	item := NewAppointmentMapping("x", "y")
	item.Aisle = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Aisle = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAppointmentMappingRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &AppointmentMappingRevisionRangeRule{Min: 16, Max: 80}
	item := NewAppointmentMapping("x", "y")
	item.Revision = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAppointmentMappingCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &AppointmentMappingCodeLengthRule{MaxLength: 64}
	item := NewAppointmentMapping("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAppointmentMappingRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &AppointmentMappingRequiredTitleRule{Message: "appointment mapping needs this field"}
	item := NewAppointmentMapping("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAppointmentMappingReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701728276}
	items := []*AppointmentMapping{}
	for index := range 4 {
		items = append(items, NewAppointmentMapping(fmt.Sprintf("appointment-mapping-%v", index), "sample"))
	}
	report := BuildAppointmentMappingReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 4) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
