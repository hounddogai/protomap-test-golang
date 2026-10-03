package profile

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDelistingForecastStartsInNew(t *testing.T) {
	item := NewDelistingForecast("code-705", "label-651")
	if got, want := item.Status, DelistingForecastStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDelistingForecastMovesToQueued(t *testing.T) {
	item := NewDelistingForecast("code-705", "label-651")
	if err := item.MoveTo(DelistingForecastStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DelistingForecastStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDelistingForecastRejectsMovesFromFailed(t *testing.T) {
	item := NewDelistingForecast("code-705", "label-651")
	item.Status = DelistingForecastStatusFailed
	if err := item.MoveTo(DelistingForecastStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDelistingForecastEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDelistingForecastEngine(flags.NewRegistry())
	item := NewDelistingForecast("code-705", "label-651")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
