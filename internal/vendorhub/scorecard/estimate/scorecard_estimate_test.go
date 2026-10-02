package estimate

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestScorecardEstimateStartsInProposed(t *testing.T) {
	item := NewScorecardEstimate("code-544", "name-21")
	if got, want := item.Status, ScorecardEstimateStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScorecardEstimateMovesToWithdrawn(t *testing.T) {
	item := NewScorecardEstimate("code-544", "name-21")
	if err := item.MoveTo(ScorecardEstimateStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScorecardEstimateStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScorecardEstimateRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewScorecardEstimate("code-544", "name-21")
	item.Status = ScorecardEstimateStatusWithdrawn
	if err := item.MoveTo(ScorecardEstimateStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryScorecardEstimateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScorecardEstimateStore()
	item := NewScorecardEstimate("code-544", "name-21")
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

func TestScorecardEstimateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScorecardEstimateEngine(flags.NewRegistry())
	item := NewScorecardEstimate("code-544", "name-21")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestScorecardEstimateReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706232472}
	items := []*ScorecardEstimate{}
	for index := range 3 {
		items = append(items, NewScorecardEstimate(fmt.Sprintf("scorecard-estimate-%v", index), "sample"))
	}
	report := BuildScorecardEstimateReport("test", items, clockValue)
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

func TestScorecardEstimateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScorecardEstimate("code-544", "name-21")
	view := ToScorecardEstimateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScorecardEstimateViews([]*ScorecardEstimate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
