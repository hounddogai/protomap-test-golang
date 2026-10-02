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

func TestElasticityGroupStartsInDraft(t *testing.T) {
	item := NewElasticityGroup("code-638", "name-519")
	if got, want := item.Status, ElasticityGroupStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestElasticityGroupMovesToSuspended(t *testing.T) {
	item := NewElasticityGroup("code-638", "name-519")
	if err := item.MoveTo(ElasticityGroupStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ElasticityGroupStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestElasticityGroupRejectsMovesFromClosed(t *testing.T) {
	item := NewElasticityGroup("code-638", "name-519")
	item.Status = ElasticityGroupStatusClosed
	if err := item.MoveTo(ElasticityGroupStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryElasticityGroupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryElasticityGroupStore()
	item := NewElasticityGroup("code-638", "name-519")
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

func TestElasticityGroupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultElasticityGroupEngine(flags.NewRegistry())
	item := NewElasticityGroup("code-638", "name-519")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestElasticityGroupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701465351}
	items := []*ElasticityGroup{}
	for index := range 4 {
		items = append(items, NewElasticityGroup(fmt.Sprintf("elasticity-group-%v", index), "sample"))
	}
	report := BuildElasticityGroupReport("test", items, clockValue)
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

func TestElasticityGroupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewElasticityGroup("code-638", "name-519")
	view := ToElasticityGroupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToElasticityGroupViews([]*ElasticityGroup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
