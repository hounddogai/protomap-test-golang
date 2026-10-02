package ledger

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRollingForecastRunMetricStartsInRequested(t *testing.T) {
	item := NewRollingForecastRunMetric("code-208", "label-50")
	if got, want := item.Status, RollingForecastRunMetricStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingForecastRunMetricMovesToRevoked(t *testing.T) {
	item := NewRollingForecastRunMetric("code-208", "label-50")
	if err := item.MoveTo(RollingForecastRunMetricStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingForecastRunMetricStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingForecastRunMetricRejectsMovesFromExpired(t *testing.T) {
	item := NewRollingForecastRunMetric("code-208", "label-50")
	item.Status = RollingForecastRunMetricStatusExpired
	if err := item.MoveTo(RollingForecastRunMetricStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryRollingForecastRunMetricStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRollingForecastRunMetricStore()
	item := NewRollingForecastRunMetric("code-208", "label-50")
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

func TestRollingForecastRunMetricEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRollingForecastRunMetricEngine(flags.NewRegistry())
	item := NewRollingForecastRunMetric("code-208", "label-50")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRollingForecastRunMetricViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRollingForecastRunMetric("code-208", "label-50")
	view := ToRollingForecastRunMetricView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRollingForecastRunMetricViews([]*RollingForecastRunMetric{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
