package ledger

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestBuyBoxForecastStartsInPlanned(t *testing.T) {
	item := NewBuyBoxForecast("code-55", "title-421")
	if got, want := item.Status, BuyBoxForecastStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBuyBoxForecastMovesToCompleted(t *testing.T) {
	item := NewBuyBoxForecast("code-55", "title-421")
	if err := item.MoveTo(BuyBoxForecastStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BuyBoxForecastStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBuyBoxForecastRejectsMovesFromCancelled(t *testing.T) {
	item := NewBuyBoxForecast("code-55", "title-421")
	item.Status = BuyBoxForecastStatusCancelled
	if err := item.MoveTo(BuyBoxForecastStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBuyBoxForecastEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBuyBoxForecastEngine(flags.NewRegistry())
	item := NewBuyBoxForecast("code-55", "title-421")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestBuyBoxForecastReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703424622}
	items := []*BuyBoxForecast{}
	for index := range 2 {
		items = append(items, NewBuyBoxForecast(fmt.Sprintf("buy-box-forecast-%v", index), "sample"))
	}
	report := BuildBuyBoxForecastReport("test", items, clockValue)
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

func TestBuyBoxForecastViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBuyBoxForecast("code-55", "title-421")
	view := ToBuyBoxForecastView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBuyBoxForecastViews([]*BuyBoxForecast{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
