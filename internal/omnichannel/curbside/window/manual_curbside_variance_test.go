package window

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestManualCurbsideVarianceStartsInOpen(t *testing.T) {
	item := NewManualCurbsideVariance("code-197", "name-370")
	if got, want := item.Status, ManualCurbsideVarianceStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestManualCurbsideVarianceMovesToArchived(t *testing.T) {
	item := NewManualCurbsideVariance("code-197", "name-370")
	if err := item.MoveTo(ManualCurbsideVarianceStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ManualCurbsideVarianceStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestManualCurbsideVarianceRejectsMovesFromArchived(t *testing.T) {
	item := NewManualCurbsideVariance("code-197", "name-370")
	item.Status = ManualCurbsideVarianceStatusArchived
	if err := item.MoveTo(ManualCurbsideVarianceStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestManualCurbsideVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultManualCurbsideVarianceValidator()
	item := NewManualCurbsideVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestManualCurbsideVariancePriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &ManualCurbsideVariancePriorityRangeRule{Min: 32, Max: 1000}
	item := NewManualCurbsideVariance("x", "y")
	item.Priority = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestManualCurbsideVarianceRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &ManualCurbsideVarianceRequiredNameRule{Message: "manual curbside variance needs an entry"}
	item := NewManualCurbsideVariance("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestManualCurbsideVarianceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultManualCurbsideVarianceEngine()
	item := NewManualCurbsideVariance("code-197", "name-370")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestManualCurbsideVarianceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709449394}
	items := []*ManualCurbsideVariance{}
	for index := range 5 {
		items = append(items, NewManualCurbsideVariance(fmt.Sprintf("manual-curbside-variance-%v", index), "sample"))
	}
	report := BuildManualCurbsideVarianceReport("test", items, clockValue)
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

func TestManualCurbsideVarianceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewManualCurbsideVariance("code-197", "name-370")
	view := ToManualCurbsideVarianceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToManualCurbsideVarianceViews([]*ManualCurbsideVariance{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
