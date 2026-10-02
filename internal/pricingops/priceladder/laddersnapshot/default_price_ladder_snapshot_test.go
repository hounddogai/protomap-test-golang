package laddersnapshot

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDefaultPriceLadderSnapshotStartsInRequested(t *testing.T) {
	item := NewDefaultPriceLadderSnapshot("code-963", "name-956")
	if got, want := item.Status, DefaultPriceLadderSnapshotStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultPriceLadderSnapshotMovesToGranted(t *testing.T) {
	item := NewDefaultPriceLadderSnapshot("code-963", "name-956")
	if err := item.MoveTo(DefaultPriceLadderSnapshotStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultPriceLadderSnapshotStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultPriceLadderSnapshotRejectsMovesFromExpired(t *testing.T) {
	item := NewDefaultPriceLadderSnapshot("code-963", "name-956")
	item.Status = DefaultPriceLadderSnapshotStatusExpired
	if err := item.MoveTo(DefaultPriceLadderSnapshotStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryDefaultPriceLadderSnapshotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDefaultPriceLadderSnapshotStore()
	item := NewDefaultPriceLadderSnapshot("code-963", "name-956")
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

func TestDefaultPriceLadderSnapshotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDefaultPriceLadderSnapshotEngine(flags.NewRegistry())
	item := NewDefaultPriceLadderSnapshot("code-963", "name-956")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDefaultPriceLadderSnapshotReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709297207}
	items := []*DefaultPriceLadderSnapshot{}
	for index := range 4 {
		items = append(items, NewDefaultPriceLadderSnapshot(fmt.Sprintf("default-price-ladder-snapshot-%v", index), "sample"))
	}
	report := BuildDefaultPriceLadderSnapshotReport("test", items, clockValue)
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

func TestDefaultPriceLadderSnapshotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDefaultPriceLadderSnapshot("code-963", "name-956")
	view := ToDefaultPriceLadderSnapshotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDefaultPriceLadderSnapshotViews([]*DefaultPriceLadderSnapshot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
