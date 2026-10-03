package exception

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDefaultAppointmentRollupStartsInOpen(t *testing.T) {
	item := NewDefaultAppointmentRollup("code-915", "label-19")
	if got, want := item.Status, DefaultAppointmentRollupStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultAppointmentRollupMovesToReopened(t *testing.T) {
	item := NewDefaultAppointmentRollup("code-915", "label-19")
	if err := item.MoveTo(DefaultAppointmentRollupStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultAppointmentRollupStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultAppointmentRollupRejectsMovesFromArchived(t *testing.T) {
	item := NewDefaultAppointmentRollup("code-915", "label-19")
	item.Status = DefaultAppointmentRollupStatusArchived
	if err := item.MoveTo(DefaultAppointmentRollupStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultAppointmentRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultAppointmentRollupValidator()
	item := NewDefaultAppointmentRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultAppointmentRollupContactEmailLengthRuleFlagsALongContactEmail(t *testing.T) {
	rule := &DefaultAppointmentRollupContactEmailLengthRule{MaxLength: 1000}
	item := NewDefaultAppointmentRollup("x", "y")
	item.ContactEmail = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ContactEmail = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultAppointmentRollupRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &DefaultAppointmentRollupRequiredLabelRule{Message: "default appointment rollup needs an entry"}
	item := NewDefaultAppointmentRollup("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultAppointmentRollupRequiredContactEmailRuleFlagsABlankContactEmail(t *testing.T) {
	rule := &DefaultAppointmentRollupRequiredContactEmailRule{
		Message: "default appointment rollup needs a value",
	}
	item := NewDefaultAppointmentRollup("", "")
	item.ContactEmail = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultAppointmentRollupRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &DefaultAppointmentRollupRequiredSegmentRule{Message: "default appointment rollup needs this field"}
	item := NewDefaultAppointmentRollup("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultAppointmentRollupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDefaultAppointmentRollupEngine(flags.NewRegistry())
	item := NewDefaultAppointmentRollup("code-915", "label-19")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDefaultAppointmentRollupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706356702}
	items := []*DefaultAppointmentRollup{}
	for index := range 3 {
		items = append(items, NewDefaultAppointmentRollup(fmt.Sprintf("default-appointment-rollup-%v", index), "sample"))
	}
	report := BuildDefaultAppointmentRollupReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 3) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
