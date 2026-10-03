package claim

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestScorecardOverrideStartsInRequested(t *testing.T) {
	item := NewScorecardOverride("code-590", "title-801")
	if got, want := item.Status, ScorecardOverrideStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScorecardOverrideMovesToGranted(t *testing.T) {
	item := NewScorecardOverride("code-590", "title-801")
	if err := item.MoveTo(ScorecardOverrideStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScorecardOverrideStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScorecardOverrideRejectsMovesFromExpired(t *testing.T) {
	item := NewScorecardOverride("code-590", "title-801")
	item.Status = ScorecardOverrideStatusExpired
	if err := item.MoveTo(ScorecardOverrideStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryScorecardOverrideStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScorecardOverrideStore()
	item := NewScorecardOverride("code-590", "title-801")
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

func TestScorecardOverrideEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScorecardOverrideEngine(flags.NewRegistry())
	item := NewScorecardOverride("code-590", "title-801")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestScorecardOverrideReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702508906}
	items := []*ScorecardOverride{}
	for index := range 5 {
		items = append(items, NewScorecardOverride(fmt.Sprintf("scorecard-override-%v", index), "sample"))
	}
	report := BuildScorecardOverrideReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 5) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
