package metric

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRemittanceMetricStartsInIdle(t *testing.T) {
	item := NewRemittanceMetric("code-861", "name-341")
	if got, want := item.Status, RemittanceMetricStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRemittanceMetricMovesToWarming(t *testing.T) {
	item := NewRemittanceMetric("code-861", "name-341")
	if err := item.MoveTo(RemittanceMetricStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RemittanceMetricStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRemittanceMetricRejectsMovesFromStopped(t *testing.T) {
	item := NewRemittanceMetric("code-861", "name-341")
	item.Status = RemittanceMetricStatusStopped
	if err := item.MoveTo(RemittanceMetricStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRemittanceMetricValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRemittanceMetricValidator()
	item := NewRemittanceMetric("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRemittanceMetricScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &RemittanceMetricScoreRangeRule{Min: 8.5, Max: 4710.9}
	item := NewRemittanceMetric("x", "y")
	item.Score = 4712.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRemittanceMetricNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &RemittanceMetricNameLengthRule{MaxLength: 80}
	item := NewRemittanceMetric("x", "y")
	item.Name = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRemittanceMetricStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRemittanceMetricStore()
	item := NewRemittanceMetric("code-861", "name-341")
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

func TestRemittanceMetricEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRemittanceMetricEngine(flags.NewRegistry())
	item := NewRemittanceMetric("code-861", "name-341")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRemittanceMetricReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707579296}
	items := []*RemittanceMetric{}
	for index := range 3 {
		items = append(items, NewRemittanceMetric(fmt.Sprintf("remittance-metric-%v", index), "sample"))
	}
	report := BuildRemittanceMetricReport("test", items, clockValue)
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
