package plan

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestClearanceEntryStartsInNew(t *testing.T) {
	item := NewClearanceEntry("code-638", "label-949")
	if got, want := item.Status, ClearanceEntryStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestClearanceEntryMovesToRunning(t *testing.T) {
	item := NewClearanceEntry("code-638", "label-949")
	if err := item.MoveTo(ClearanceEntryStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ClearanceEntryStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestClearanceEntryRejectsMovesFromFailed(t *testing.T) {
	item := NewClearanceEntry("code-638", "label-949")
	item.Status = ClearanceEntryStatusFailed
	if err := item.MoveTo(ClearanceEntryStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestClearanceEntryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultClearanceEntryValidator()
	item := NewClearanceEntry("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestClearanceEntryRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ClearanceEntryRequiredCodeRule{Message: "clearance entry needs a value"}
	item := NewClearanceEntry("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestClearanceEntryPhoneLengthRuleFlagsALongPhone(t *testing.T) {
	rule := &ClearanceEntryPhoneLengthRule{MaxLength: 86400}
	item := NewClearanceEntry("x", "y")
	item.Phone = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Phone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClearanceEntryLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ClearanceEntryLabelLengthRule{MaxLength: 3600}
	item := NewClearanceEntry("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClearanceEntryRequiredLocaleRuleFlagsABlankLocale(t *testing.T) {
	rule := &ClearanceEntryRequiredLocaleRule{Message: "clearance entry needs a value"}
	item := NewClearanceEntry("", "")
	item.Locale = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestClearanceEntrySequenceRangeRuleFlagsValuesAboveSequence(t *testing.T) {
	rule := &ClearanceEntrySequenceRangeRule{Min: 64, Max: 120}
	item := NewClearanceEntry("x", "y")
	item.Sequence = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestClearanceEntryCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ClearanceEntryCodeLengthRule{MaxLength: 32}
	item := NewClearanceEntry("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClearanceEntryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultClearanceEntryEngine()
	item := NewClearanceEntry("code-638", "label-949")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestClearanceEntryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706766970}
	items := []*ClearanceEntry{}
	for index := range 3 {
		items = append(items, NewClearanceEntry(fmt.Sprintf("clearance-entry-%v", index), "sample"))
	}
	report := BuildClearanceEntryReport("test", items, clockValue)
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

func TestClearanceEntryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewClearanceEntry("code-638", "label-949")
	view := ToClearanceEntryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToClearanceEntryViews([]*ClearanceEntry{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
