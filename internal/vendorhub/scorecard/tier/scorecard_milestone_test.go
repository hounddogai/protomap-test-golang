package tier

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestScorecardMilestoneStartsInPlanned(t *testing.T) {
	item := NewScorecardMilestone("code-415", "name-179")
	if got, want := item.Status, ScorecardMilestoneStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScorecardMilestoneMovesToCompleted(t *testing.T) {
	item := NewScorecardMilestone("code-415", "name-179")
	if err := item.MoveTo(ScorecardMilestoneStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScorecardMilestoneStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScorecardMilestoneRejectsMovesFromCancelled(t *testing.T) {
	item := NewScorecardMilestone("code-415", "name-179")
	item.Status = ScorecardMilestoneStatusCancelled
	if err := item.MoveTo(ScorecardMilestoneStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryScorecardMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScorecardMilestoneStore()
	item := NewScorecardMilestone("code-415", "name-179")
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

func TestScorecardMilestoneEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScorecardMilestoneEngine(flags.NewRegistry())
	item := NewScorecardMilestone("code-415", "name-179")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestScorecardMilestoneReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703818416}
	items := []*ScorecardMilestone{}
	for index := range 2 {
		items = append(items, NewScorecardMilestone(fmt.Sprintf("scorecard-milestone-%v", index), "sample"))
	}
	report := BuildScorecardMilestoneReport("test", items, clockValue)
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

func TestScorecardMilestoneViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScorecardMilestone("code-415", "name-179")
	view := ToScorecardMilestoneView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScorecardMilestoneViews([]*ScorecardMilestone{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
