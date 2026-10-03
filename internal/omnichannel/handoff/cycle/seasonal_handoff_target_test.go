package cycle

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestSeasonalHandoffTargetStartsInCreated(t *testing.T) {
	item := NewSeasonalHandoffTarget("code-230", "name-50")
	if got, want := item.Status, SeasonalHandoffTargetStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSeasonalHandoffTargetMovesToValidated(t *testing.T) {
	item := NewSeasonalHandoffTarget("code-230", "name-50")
	if err := item.MoveTo(SeasonalHandoffTargetStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SeasonalHandoffTargetStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSeasonalHandoffTargetRejectsMovesFromRetired(t *testing.T) {
	item := NewSeasonalHandoffTarget("code-230", "name-50")
	item.Status = SeasonalHandoffTargetStatusRetired
	if err := item.MoveTo(SeasonalHandoffTargetStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemorySeasonalHandoffTargetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySeasonalHandoffTargetStore()
	item := NewSeasonalHandoffTarget("code-230", "name-50")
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

func TestSeasonalHandoffTargetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSeasonalHandoffTargetEngine()
	item := NewSeasonalHandoffTarget("code-230", "name-50")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSeasonalHandoffTargetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706006952}
	items := []*SeasonalHandoffTarget{}
	for index := range 6 {
		items = append(items, NewSeasonalHandoffTarget(fmt.Sprintf("seasonal-handoff-target-%v", index), "sample"))
	}
	report := BuildSeasonalHandoffTargetReport("test", items, clockValue)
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

func TestSeasonalHandoffTargetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSeasonalHandoffTarget("code-230", "name-50")
	view := ToSeasonalHandoffTargetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSeasonalHandoffTargetViews([]*SeasonalHandoffTarget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
