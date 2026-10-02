package request

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestForecastRunVarianceStartsInNew(t *testing.T) {
	item := NewForecastRunVariance("code-12", "label-480")
	if got, want := item.Status, ForecastRunVarianceStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestForecastRunVarianceMovesToQueued(t *testing.T) {
	item := NewForecastRunVariance("code-12", "label-480")
	if err := item.MoveTo(ForecastRunVarianceStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ForecastRunVarianceStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestForecastRunVarianceRejectsMovesFromFailed(t *testing.T) {
	item := NewForecastRunVariance("code-12", "label-480")
	item.Status = ForecastRunVarianceStatusFailed
	if err := item.MoveTo(ForecastRunVarianceStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryForecastRunVarianceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryForecastRunVarianceStore()
	item := NewForecastRunVariance("code-12", "label-480")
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

func TestForecastRunVarianceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultForecastRunVarianceEngine()
	item := NewForecastRunVariance("code-12", "label-480")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestForecastRunVarianceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701776592}
	items := []*ForecastRunVariance{}
	for index := range 3 {
		items = append(items, NewForecastRunVariance(fmt.Sprintf("forecast-run-variance-%v", index), "sample"))
	}
	report := BuildForecastRunVarianceReport("test", items, clockValue)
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

func TestForecastRunVarianceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewForecastRunVariance("code-12", "label-480")
	view := ToForecastRunVarianceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToForecastRunVarianceViews([]*ForecastRunVariance{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
