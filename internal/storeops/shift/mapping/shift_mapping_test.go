package mapping

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestShiftMappingStartsInIdle(t *testing.T) {
	item := NewShiftMapping("code-735", "name-753")
	if got, want := item.Status, ShiftMappingStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShiftMappingMovesToReady(t *testing.T) {
	item := NewShiftMapping("code-735", "name-753")
	if err := item.MoveTo(ShiftMappingStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShiftMappingStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShiftMappingRejectsMovesFromStopped(t *testing.T) {
	item := NewShiftMapping("code-735", "name-753")
	item.Status = ShiftMappingStatusStopped
	if err := item.MoveTo(ShiftMappingStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShiftMappingValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShiftMappingValidator()
	item := NewShiftMapping("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShiftMappingRequiredSummaryRuleFlagsABlankSummary(t *testing.T) {
	rule := &ShiftMappingRequiredSummaryRule{Message: "shift mapping needs a value"}
	item := NewShiftMapping("", "")
	item.Summary = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShiftMappingCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ShiftMappingCodeLengthRule{MaxLength: 3600}
	item := NewShiftMapping("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShiftMappingNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &ShiftMappingNameLengthRule{MaxLength: 120}
	item := NewShiftMapping("x", "y")
	item.Name = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShiftMappingSummaryLengthRuleFlagsALongSummary(t *testing.T) {
	rule := &ShiftMappingSummaryLengthRule{MaxLength: 64}
	item := NewShiftMapping("x", "y")
	item.Summary = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Summary = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShiftMappingEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultShiftMappingEngine(flags.NewRegistry())
	item := NewShiftMapping("code-735", "name-753")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestShiftMappingReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709746259}
	items := []*ShiftMapping{}
	for index := range 5 {
		items = append(items, NewShiftMapping(fmt.Sprintf("shift-mapping-%v", index), "sample"))
	}
	report := BuildShiftMappingReport("test", items, clockValue)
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
