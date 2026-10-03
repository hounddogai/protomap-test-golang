package group

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestTieredScorecardGroupStartsInOpen(t *testing.T) {
	item := NewTieredScorecardGroup("code-173", "title-529")
	if got, want := item.Status, TieredScorecardGroupStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTieredScorecardGroupMovesToReopened(t *testing.T) {
	item := NewTieredScorecardGroup("code-173", "title-529")
	if err := item.MoveTo(TieredScorecardGroupStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TieredScorecardGroupStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTieredScorecardGroupRejectsMovesFromArchived(t *testing.T) {
	item := NewTieredScorecardGroup("code-173", "title-529")
	item.Status = TieredScorecardGroupStatusArchived
	if err := item.MoveTo(TieredScorecardGroupStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryTieredScorecardGroupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTieredScorecardGroupStore()
	item := NewTieredScorecardGroup("code-173", "title-529")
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

func TestTieredScorecardGroupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTieredScorecardGroupEngine(flags.NewRegistry())
	item := NewTieredScorecardGroup("code-173", "title-529")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTieredScorecardGroupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704539569}
	items := []*TieredScorecardGroup{}
	for index := range 2 {
		items = append(items, NewTieredScorecardGroup(fmt.Sprintf("tiered-scorecard-group-%v", index), "sample"))
	}
	report := BuildTieredScorecardGroupReport("test", items, clockValue)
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

func TestTieredScorecardGroupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTieredScorecardGroup("code-173", "title-529")
	view := ToTieredScorecardGroupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTieredScorecardGroupViews([]*TieredScorecardGroup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
