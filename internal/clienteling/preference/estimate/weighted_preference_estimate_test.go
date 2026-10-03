package estimate

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestWeightedPreferenceEstimateStartsInPlanned(t *testing.T) {
	item := NewWeightedPreferenceEstimate("code-340", "name-674")
	if got, want := item.Status, WeightedPreferenceEstimateStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedPreferenceEstimateMovesToInProgress(t *testing.T) {
	item := NewWeightedPreferenceEstimate("code-340", "name-674")
	if err := item.MoveTo(WeightedPreferenceEstimateStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedPreferenceEstimateStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedPreferenceEstimateRejectsMovesFromCancelled(t *testing.T) {
	item := NewWeightedPreferenceEstimate("code-340", "name-674")
	item.Status = WeightedPreferenceEstimateStatusCancelled
	if err := item.MoveTo(WeightedPreferenceEstimateStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryWeightedPreferenceEstimateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWeightedPreferenceEstimateStore()
	item := NewWeightedPreferenceEstimate("code-340", "name-674")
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

func TestWeightedPreferenceEstimateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWeightedPreferenceEstimateEngine(flags.NewRegistry())
	item := NewWeightedPreferenceEstimate("code-340", "name-674")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestWeightedPreferenceEstimateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewWeightedPreferenceEstimate("code-340", "name-674")
	view := ToWeightedPreferenceEstimateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToWeightedPreferenceEstimateViews([]*WeightedPreferenceEstimate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
