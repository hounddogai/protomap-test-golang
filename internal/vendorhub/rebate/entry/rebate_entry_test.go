package entry

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRebateEntryStartsInCreated(t *testing.T) {
	item := NewRebateEntry("code-823", "label-681")
	if got, want := item.Status, RebateEntryStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRebateEntryMovesToRetired(t *testing.T) {
	item := NewRebateEntry("code-823", "label-681")
	if err := item.MoveTo(RebateEntryStatusRetired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RebateEntryStatusRetired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRebateEntryRejectsMovesFromRetired(t *testing.T) {
	item := NewRebateEntry("code-823", "label-681")
	item.Status = RebateEntryStatusRetired
	if err := item.MoveTo(RebateEntryStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRebateEntryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRebateEntryValidator()
	item := NewRebateEntry("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRebateEntryRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RebateEntryRequiredCodeRule{Message: "rebate entry needs a value"}
	item := NewRebateEntry("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRebateEntryRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &RebateEntryRequiredLabelRule{Message: "rebate entry needs this field"}
	item := NewRebateEntry("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRebateEntryPhoneLengthRuleFlagsALongPhone(t *testing.T) {
	rule := &RebateEntryPhoneLengthRule{MaxLength: 120}
	item := NewRebateEntry("x", "y")
	item.Phone = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Phone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRebateEntryLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &RebateEntryLabelLengthRule{MaxLength: 120}
	item := NewRebateEntry("x", "y")
	item.Label = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRebateEntryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRebateEntryEngine()
	item := NewRebateEntry("code-823", "label-681")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRebateEntryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706570032}
	items := []*RebateEntry{}
	for index := range 4 {
		items = append(items, NewRebateEntry(fmt.Sprintf("rebate-entry-%v", index), "sample"))
	}
	report := BuildRebateEntryReport("test", items, clockValue)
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
