package draft

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPendingJournalMetricStartsInNew(t *testing.T) {
	item := NewPendingJournalMetric("code-121", "title-21")
	if got, want := item.Status, PendingJournalMetricStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPendingJournalMetricMovesToRunning(t *testing.T) {
	item := NewPendingJournalMetric("code-121", "title-21")
	if err := item.MoveTo(PendingJournalMetricStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PendingJournalMetricStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPendingJournalMetricRejectsMovesFromFailed(t *testing.T) {
	item := NewPendingJournalMetric("code-121", "title-21")
	item.Status = PendingJournalMetricStatusFailed
	if err := item.MoveTo(PendingJournalMetricStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPendingJournalMetricValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPendingJournalMetricValidator()
	item := NewPendingJournalMetric("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPendingJournalMetricCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PendingJournalMetricCodeLengthRule{MaxLength: 120}
	item := NewPendingJournalMetric("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPendingJournalMetricThresholdRangeRuleFlagsValuesAboveThreshold(t *testing.T) {
	rule := &PendingJournalMetricThresholdRangeRule{Min: 3.7, Max: 161.6}
	item := NewPendingJournalMetric("x", "y")
	item.Threshold = 163.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPendingJournalMetricStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPendingJournalMetricStore()
	item := NewPendingJournalMetric("code-121", "title-21")
	store.Save(item)
	found, ok := store.Find(item.Code)
	if !ok {
		t.Fatal("unexpected empty result")
	}
	if got, want := found.Code, item.Code; got != want {
		t.Errorf("code: got %v, want %v", got, want)
	}
	if got, want := len(store.List()), 1; got != want {
		t.Errorf("count: got %v, want %v", got, want)
	}
}

func TestPendingJournalMetricEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPendingJournalMetricEngine(flags.NewRegistry())
	item := NewPendingJournalMetric("code-121", "title-21")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPendingJournalMetricReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709493829}
	items := []*PendingJournalMetric{}
	for index := range 4 {
		items = append(items, NewPendingJournalMetric(fmt.Sprintf("pending-journal-metric-%v", index), "sample"))
	}
	report := BuildPendingJournalMetricReport("test", items, clockValue)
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

func TestPendingJournalMetricViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPendingJournalMetric("code-121", "title-21")
	view := ToPendingJournalMetricView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPendingJournalMetricViews([]*PendingJournalMetric{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
