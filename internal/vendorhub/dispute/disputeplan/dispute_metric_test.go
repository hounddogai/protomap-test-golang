package disputeplan

import (
	"strings"
	"testing"
)

func TestDisputeMetricStartsInCreated(t *testing.T) {
	item := NewDisputeMetric("code-203", "name-717")
	if got, want := item.Status, DisputeMetricStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDisputeMetricMovesToPublished(t *testing.T) {
	item := NewDisputeMetric("code-203", "name-717")
	if err := item.MoveTo(DisputeMetricStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DisputeMetricStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDisputeMetricRejectsMovesFromRetired(t *testing.T) {
	item := NewDisputeMetric("code-203", "name-717")
	item.Status = DisputeMetricStatusRetired
	if err := item.MoveTo(DisputeMetricStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryDisputeMetricStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDisputeMetricStore()
	item := NewDisputeMetric("code-203", "name-717")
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

func TestDisputeMetricEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDisputeMetricEngine()
	item := NewDisputeMetric("code-203", "name-717")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDisputeMetricViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDisputeMetric("code-203", "name-717")
	view := ToDisputeMetricView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDisputeMetricViews([]*DisputeMetric{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
