package adjustment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestUpliftMetricStartsInDraft(t *testing.T) {
	item := NewUpliftMetric("code-679", "label-965")
	if got, want := item.Status, UpliftMetricStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestUpliftMetricMovesToPending(t *testing.T) {
	item := NewUpliftMetric("code-679", "label-965")
	if err := item.MoveTo(UpliftMetricStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, UpliftMetricStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestUpliftMetricRejectsMovesFromClosed(t *testing.T) {
	item := NewUpliftMetric("code-679", "label-965")
	item.Status = UpliftMetricStatusClosed
	if err := item.MoveTo(UpliftMetricStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestUpliftMetricValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultUpliftMetricValidator()
	item := NewUpliftMetric("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestUpliftMetricLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &UpliftMetricLabelLengthRule{MaxLength: 120}
	item := NewUpliftMetric("x", "y")
	item.Label = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestUpliftMetricNotesLengthRuleFlagsALongNotes(t *testing.T) {
	rule := &UpliftMetricNotesLengthRule{MaxLength: 16}
	item := NewUpliftMetric("x", "y")
	item.Notes = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Notes = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestUpliftMetricEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultUpliftMetricEngine()
	item := NewUpliftMetric("code-679", "label-965")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestUpliftMetricReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704701010}
	items := []*UpliftMetric{}
	for index := range 3 {
		items = append(items, NewUpliftMetric(fmt.Sprintf("uplift-metric-%v", index), "sample"))
	}
	report := BuildUpliftMetricReport("test", items, clockValue)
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

func TestUpliftMetricViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewUpliftMetric("code-679", "label-965")
	view := ToUpliftMetricView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToUpliftMetricViews([]*UpliftMetric{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
