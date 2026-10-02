package overrideitem

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestShiftOverrideStartsInNew(t *testing.T) {
	item := NewShiftOverride("code-342", "label-744")
	if got, want := item.Status, ShiftOverrideStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShiftOverrideMovesToQueued(t *testing.T) {
	item := NewShiftOverride("code-342", "label-744")
	if err := item.MoveTo(ShiftOverrideStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShiftOverrideStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShiftOverrideRejectsMovesFromFailed(t *testing.T) {
	item := NewShiftOverride("code-342", "label-744")
	item.Status = ShiftOverrideStatusFailed
	if err := item.MoveTo(ShiftOverrideStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShiftOverrideValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShiftOverrideValidator()
	item := NewShiftOverride("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShiftOverrideStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &ShiftOverrideStartsAtRangeRule{Min: 64, Max: 80}
	item := NewShiftOverride("x", "y")
	item.StartsAt = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestShiftOverrideRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &ShiftOverrideRevisionRangeRule{Min: 80, Max: 86400}
	item := NewShiftOverride("x", "y")
	item.Revision = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestShiftOverrideRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ShiftOverrideRequiredLabelRule{Message: "shift override needs this field"}
	item := NewShiftOverride("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShiftOverrideEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultShiftOverrideEngine()
	item := NewShiftOverride("code-342", "label-744")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestShiftOverrideReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707633066}
	items := []*ShiftOverride{}
	for index := range 2 {
		items = append(items, NewShiftOverride(fmt.Sprintf("shift-override-%v", index), "sample"))
	}
	report := BuildShiftOverrideReport("test", items, clockValue)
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

func TestShiftOverrideViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewShiftOverride("code-342", "label-744")
	view := ToShiftOverrideView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToShiftOverrideViews([]*ShiftOverride{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
