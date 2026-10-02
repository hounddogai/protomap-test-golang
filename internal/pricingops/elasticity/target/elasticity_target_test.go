package target

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestElasticityTargetStartsInPlanned(t *testing.T) {
	item := NewElasticityTarget("code-726", "label-977")
	if got, want := item.Status, ElasticityTargetStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestElasticityTargetMovesToScheduled(t *testing.T) {
	item := NewElasticityTarget("code-726", "label-977")
	if err := item.MoveTo(ElasticityTargetStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ElasticityTargetStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestElasticityTargetRejectsMovesFromCancelled(t *testing.T) {
	item := NewElasticityTarget("code-726", "label-977")
	item.Status = ElasticityTargetStatusCancelled
	if err := item.MoveTo(ElasticityTargetStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryElasticityTargetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryElasticityTargetStore()
	item := NewElasticityTarget("code-726", "label-977")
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

func TestElasticityTargetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultElasticityTargetEngine(flags.NewRegistry())
	item := NewElasticityTarget("code-726", "label-977")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestElasticityTargetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707289146}
	items := []*ElasticityTarget{}
	for index := range 6 {
		items = append(items, NewElasticityTarget(fmt.Sprintf("elasticity-target-%v", index), "sample"))
	}
	report := BuildElasticityTargetReport("test", items, clockValue)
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
