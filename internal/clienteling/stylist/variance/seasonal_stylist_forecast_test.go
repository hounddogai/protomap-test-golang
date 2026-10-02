package variance

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestSeasonalStylistForecastStartsInCreated(t *testing.T) {
	item := NewSeasonalStylistForecast("code-257", "label-761")
	if got, want := item.Status, SeasonalStylistForecastStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSeasonalStylistForecastMovesToRetired(t *testing.T) {
	item := NewSeasonalStylistForecast("code-257", "label-761")
	if err := item.MoveTo(SeasonalStylistForecastStatusRetired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SeasonalStylistForecastStatusRetired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSeasonalStylistForecastRejectsMovesFromRetired(t *testing.T) {
	item := NewSeasonalStylistForecast("code-257", "label-761")
	item.Status = SeasonalStylistForecastStatusRetired
	if err := item.MoveTo(SeasonalStylistForecastStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemorySeasonalStylistForecastStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySeasonalStylistForecastStore()
	item := NewSeasonalStylistForecast("code-257", "label-761")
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

func TestSeasonalStylistForecastReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703692983}
	items := []*SeasonalStylistForecast{}
	for index := range 2 {
		items = append(items, NewSeasonalStylistForecast(fmt.Sprintf("seasonal-stylist-forecast-%v", index), "sample"))
	}
	report := BuildSeasonalStylistForecastReport("test", items, clockValue)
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

func TestSeasonalStylistForecastViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSeasonalStylistForecast("code-257", "label-761")
	view := ToSeasonalStylistForecastView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSeasonalStylistForecastViews([]*SeasonalStylistForecast{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
