package remittanceforecast

import (
	"strings"
	"testing"
)

func TestWeightedRemittanceForecastStartsInOpen(t *testing.T) {
	item := NewWeightedRemittanceForecast("code-108", "name-886")
	if got, want := item.Status, WeightedRemittanceForecastStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedRemittanceForecastMovesToResolved(t *testing.T) {
	item := NewWeightedRemittanceForecast("code-108", "name-886")
	if err := item.MoveTo(WeightedRemittanceForecastStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedRemittanceForecastStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedRemittanceForecastRejectsMovesFromArchived(t *testing.T) {
	item := NewWeightedRemittanceForecast("code-108", "name-886")
	item.Status = WeightedRemittanceForecastStatusArchived
	if err := item.MoveTo(WeightedRemittanceForecastStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryWeightedRemittanceForecastStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWeightedRemittanceForecastStore()
	item := NewWeightedRemittanceForecast("code-108", "name-886")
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

func TestWeightedRemittanceForecastViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewWeightedRemittanceForecast("code-108", "name-886")
	view := ToWeightedRemittanceForecastView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToWeightedRemittanceForecastViews([]*WeightedRemittanceForecast{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
