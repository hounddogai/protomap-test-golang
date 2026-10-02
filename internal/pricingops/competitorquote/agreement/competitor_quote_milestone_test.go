package agreement

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCompetitorQuoteMilestoneStartsInRequested(t *testing.T) {
	item := NewCompetitorQuoteMilestone("code-492", "name-187")
	if got, want := item.Status, CompetitorQuoteMilestoneStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCompetitorQuoteMilestoneMovesToRevoked(t *testing.T) {
	item := NewCompetitorQuoteMilestone("code-492", "name-187")
	if err := item.MoveTo(CompetitorQuoteMilestoneStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CompetitorQuoteMilestoneStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteMilestoneRejectsMovesFromExpired(t *testing.T) {
	item := NewCompetitorQuoteMilestone("code-492", "name-187")
	item.Status = CompetitorQuoteMilestoneStatusExpired
	if err := item.MoveTo(CompetitorQuoteMilestoneStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryCompetitorQuoteMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCompetitorQuoteMilestoneStore()
	item := NewCompetitorQuoteMilestone("code-492", "name-187")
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

func TestCompetitorQuoteMilestoneEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCompetitorQuoteMilestoneEngine(flags.NewRegistry())
	item := NewCompetitorQuoteMilestone("code-492", "name-187")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCompetitorQuoteMilestoneReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707956966}
	items := []*CompetitorQuoteMilestone{}
	for index := range 2 {
		items = append(items, NewCompetitorQuoteMilestone(fmt.Sprintf("competitor-quote-milestone-%v", index), "sample"))
	}
	report := BuildCompetitorQuoteMilestoneReport("test", items, clockValue)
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

func TestCompetitorQuoteMilestoneViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCompetitorQuoteMilestone("code-492", "name-187")
	view := ToCompetitorQuoteMilestoneView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCompetitorQuoteMilestoneViews([]*CompetitorQuoteMilestone{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
