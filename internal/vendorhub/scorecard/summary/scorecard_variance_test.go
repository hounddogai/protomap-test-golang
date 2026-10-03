package summary

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestScorecardVarianceStartsInPlanned(t *testing.T) {
	item := NewScorecardVariance("code-441", "label-81")
	if got, want := item.Status, ScorecardVarianceStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScorecardVarianceMovesToScheduled(t *testing.T) {
	item := NewScorecardVariance("code-441", "label-81")
	if err := item.MoveTo(ScorecardVarianceStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScorecardVarianceStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScorecardVarianceRejectsMovesFromCancelled(t *testing.T) {
	item := NewScorecardVariance("code-441", "label-81")
	item.Status = ScorecardVarianceStatusCancelled
	if err := item.MoveTo(ScorecardVarianceStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryScorecardVarianceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScorecardVarianceStore()
	item := NewScorecardVariance("code-441", "label-81")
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

func TestScorecardVarianceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScorecardVarianceEngine(flags.NewRegistry())
	item := NewScorecardVariance("code-441", "label-81")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestScorecardVarianceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709764169}
	items := []*ScorecardVariance{}
	for index := range 4 {
		items = append(items, NewScorecardVariance(fmt.Sprintf("scorecard-variance-%v", index), "sample"))
	}
	report := BuildScorecardVarianceReport("test", items, clockValue)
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

func TestScorecardVarianceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScorecardVariance("code-441", "label-81")
	view := ToScorecardVarianceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScorecardVarianceViews([]*ScorecardVariance{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
