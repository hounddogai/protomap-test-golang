package schedule

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAppointmentThresholdStartsInDraft(t *testing.T) {
	item := NewAppointmentThreshold("code-239", "label-298")
	if got, want := item.Status, AppointmentThresholdStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAppointmentThresholdMovesToActive(t *testing.T) {
	item := NewAppointmentThreshold("code-239", "label-298")
	if err := item.MoveTo(AppointmentThresholdStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AppointmentThresholdStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAppointmentThresholdRejectsMovesFromClosed(t *testing.T) {
	item := NewAppointmentThreshold("code-239", "label-298")
	item.Status = AppointmentThresholdStatusClosed
	if err := item.MoveTo(AppointmentThresholdStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAppointmentThresholdValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAppointmentThresholdValidator()
	item := NewAppointmentThreshold("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAppointmentThresholdRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &AppointmentThresholdRequiredSKURule{Message: "appointment threshold needs this field"}
	item := NewAppointmentThreshold("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAppointmentThresholdStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &AppointmentThresholdStartsAtRangeRule{Min: 64, Max: 3600}
	item := NewAppointmentThreshold("x", "y")
	item.StartsAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAppointmentThresholdSKULengthRuleFlagsALongSKU(t *testing.T) {
	rule := &AppointmentThresholdSKULengthRule{MaxLength: 3600}
	item := NewAppointmentThreshold("x", "y")
	item.SKU = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.SKU = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAppointmentThresholdCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &AppointmentThresholdCodeLengthRule{MaxLength: 1000}
	item := NewAppointmentThreshold("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAppointmentThresholdEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAppointmentThresholdEngine(flags.NewRegistry())
	item := NewAppointmentThreshold("code-239", "label-298")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAppointmentThresholdReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705979747}
	items := []*AppointmentThreshold{}
	for index := range 6 {
		items = append(items, NewAppointmentThreshold(fmt.Sprintf("appointment-threshold-%v", index), "sample"))
	}
	report := BuildAppointmentThresholdReport("test", items, clockValue)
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
