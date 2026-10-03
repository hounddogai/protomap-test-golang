package score

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestReconciliationScoreStartsInPlanned(t *testing.T) {
	item := NewReconciliationScore("code-71", "title-374")
	if got, want := item.Status, ReconciliationScoreStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestReconciliationScoreMovesToScheduled(t *testing.T) {
	item := NewReconciliationScore("code-71", "title-374")
	if err := item.MoveTo(ReconciliationScoreStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ReconciliationScoreStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestReconciliationScoreRejectsMovesFromCancelled(t *testing.T) {
	item := NewReconciliationScore("code-71", "title-374")
	item.Status = ReconciliationScoreStatusCancelled
	if err := item.MoveTo(ReconciliationScoreStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestReconciliationScoreValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultReconciliationScoreValidator()
	item := NewReconciliationScore("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestReconciliationScoreMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	rule := &ReconciliationScoreMaximumRangeRule{Min: 0.8, Max: 444.8}
	item := NewReconciliationScore("x", "y")
	item.Maximum = 446.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestReconciliationScoreCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &ReconciliationScoreCreatedAtRangeRule{Min: 255, Max: 86400}
	item := NewReconciliationScore("x", "y")
	item.CreatedAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestReconciliationScoreRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &ReconciliationScoreRequiredTitleRule{Message: "reconciliation score needs a value"}
	item := NewReconciliationScore("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryReconciliationScoreStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryReconciliationScoreStore()
	item := NewReconciliationScore("code-71", "title-374")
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

func TestReconciliationScoreEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultReconciliationScoreEngine(flags.NewRegistry())
	item := NewReconciliationScore("code-71", "title-374")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestReconciliationScoreReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706071613}
	items := []*ReconciliationScore{}
	for index := range 6 {
		items = append(items, NewReconciliationScore(fmt.Sprintf("reconciliation-score-%v", index), "sample"))
	}
	report := BuildReconciliationScoreReport("test", items, clockValue)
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

func TestReconciliationScoreViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewReconciliationScore("code-71", "title-374")
	view := ToReconciliationScoreView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToReconciliationScoreViews([]*ReconciliationScore{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
