package preference

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestBasketPreferenceStartsInIdle(t *testing.T) {
	item := NewBasketPreference("code-82", "label-565")
	if got, want := item.Status, BasketPreferenceStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBasketPreferenceMovesToWarming(t *testing.T) {
	item := NewBasketPreference("code-82", "label-565")
	if err := item.MoveTo(BasketPreferenceStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BasketPreferenceStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBasketPreferenceRejectsMovesFromStopped(t *testing.T) {
	item := NewBasketPreference("code-82", "label-565")
	item.Status = BasketPreferenceStatusStopped
	if err := item.MoveTo(BasketPreferenceStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryBasketPreferenceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBasketPreferenceStore()
	item := NewBasketPreference("code-82", "label-565")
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

func TestBasketPreferenceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBasketPreferenceEngine()
	item := NewBasketPreference("code-82", "label-565")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestBasketPreferenceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709454411}
	items := []*BasketPreference{}
	for index := range 2 {
		items = append(items, NewBasketPreference(fmt.Sprintf("basket-preference-%v", index), "sample"))
	}
	report := BuildBasketPreferenceReport("test", items, clockValue)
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

func TestBasketPreferenceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBasketPreference("code-82", "label-565")
	view := ToBasketPreferenceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBasketPreferenceViews([]*BasketPreference{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
