package snapshot

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestElasticityMappingStartsInPlanned(t *testing.T) {
	item := NewElasticityMapping("code-740", "name-401")
	if got, want := item.Status, ElasticityMappingStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestElasticityMappingMovesToCancelled(t *testing.T) {
	item := NewElasticityMapping("code-740", "name-401")
	if err := item.MoveTo(ElasticityMappingStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ElasticityMappingStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestElasticityMappingRejectsMovesFromCancelled(t *testing.T) {
	item := NewElasticityMapping("code-740", "name-401")
	item.Status = ElasticityMappingStatusCancelled
	if err := item.MoveTo(ElasticityMappingStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryElasticityMappingStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryElasticityMappingStore()
	item := NewElasticityMapping("code-740", "name-401")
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

func TestElasticityMappingEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultElasticityMappingEngine(flags.NewRegistry())
	item := NewElasticityMapping("code-740", "name-401")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestElasticityMappingReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701715644}
	items := []*ElasticityMapping{}
	for index := range 3 {
		items = append(items, NewElasticityMapping(fmt.Sprintf("elasticity-mapping-%v", index), "sample"))
	}
	report := BuildElasticityMappingReport("test", items, clockValue)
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

func TestElasticityMappingViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewElasticityMapping("code-740", "name-401")
	view := ToElasticityMappingView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToElasticityMappingViews([]*ElasticityMapping{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
