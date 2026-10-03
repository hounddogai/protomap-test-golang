package snapshot

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRegionalElasticitySnapshotStartsInNew(t *testing.T) {
	item := NewRegionalElasticitySnapshot("code-803", "name-720")
	if got, want := item.Status, RegionalElasticitySnapshotStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalElasticitySnapshotMovesToRunning(t *testing.T) {
	item := NewRegionalElasticitySnapshot("code-803", "name-720")
	if err := item.MoveTo(RegionalElasticitySnapshotStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalElasticitySnapshotStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalElasticitySnapshotRejectsMovesFromFailed(t *testing.T) {
	item := NewRegionalElasticitySnapshot("code-803", "name-720")
	item.Status = RegionalElasticitySnapshotStatusFailed
	if err := item.MoveTo(RegionalElasticitySnapshotStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryRegionalElasticitySnapshotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRegionalElasticitySnapshotStore()
	item := NewRegionalElasticitySnapshot("code-803", "name-720")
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

func TestRegionalElasticitySnapshotReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702683888}
	items := []*RegionalElasticitySnapshot{}
	for index := range 6 {
		items = append(items, NewRegionalElasticitySnapshot(fmt.Sprintf("regional-elasticity-snapshot-%v", index), "sample"))
	}
	report := BuildRegionalElasticitySnapshotReport("test", items, clockValue)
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

func TestRegionalElasticitySnapshotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRegionalElasticitySnapshot("code-803", "name-720")
	view := ToRegionalElasticitySnapshotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRegionalElasticitySnapshotViews([]*RegionalElasticitySnapshot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
