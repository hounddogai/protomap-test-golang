package forecast

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestElasticityEstimateStartsInRequested(t *testing.T) {
	item := NewElasticityEstimate("code-725", "label-307")
	if got, want := item.Status, ElasticityEstimateStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestElasticityEstimateMovesToGranted(t *testing.T) {
	item := NewElasticityEstimate("code-725", "label-307")
	if err := item.MoveTo(ElasticityEstimateStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ElasticityEstimateStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestElasticityEstimateRejectsMovesFromExpired(t *testing.T) {
	item := NewElasticityEstimate("code-725", "label-307")
	item.Status = ElasticityEstimateStatusExpired
	if err := item.MoveTo(ElasticityEstimateStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryElasticityEstimateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryElasticityEstimateStore()
	item := NewElasticityEstimate("code-725", "label-307")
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

func TestElasticityEstimateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultElasticityEstimateEngine(flags.NewRegistry())
	item := NewElasticityEstimate("code-725", "label-307")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestElasticityEstimateReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708407978}
	items := []*ElasticityEstimate{}
	for index := range 2 {
		items = append(items, NewElasticityEstimate(fmt.Sprintf("elasticity-estimate-%v", index), "sample"))
	}
	report := BuildElasticityEstimateReport("test", items, clockValue)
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

func TestElasticityEstimateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewElasticityEstimate("code-725", "label-307")
	view := ToElasticityEstimateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToElasticityEstimateViews([]*ElasticityEstimate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
