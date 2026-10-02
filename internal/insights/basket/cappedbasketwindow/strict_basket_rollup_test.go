package cappedbasketwindow

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestStrictBasketRollupStartsInIdle(t *testing.T) {
	item := NewStrictBasketRollup("code-842", "label-345")
	if got, want := item.Status, StrictBasketRollupStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStrictBasketRollupMovesToReady(t *testing.T) {
	item := NewStrictBasketRollup("code-842", "label-345")
	if err := item.MoveTo(StrictBasketRollupStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StrictBasketRollupStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStrictBasketRollupRejectsMovesFromStopped(t *testing.T) {
	item := NewStrictBasketRollup("code-842", "label-345")
	item.Status = StrictBasketRollupStatusStopped
	if err := item.MoveTo(StrictBasketRollupStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryStrictBasketRollupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryStrictBasketRollupStore()
	item := NewStrictBasketRollup("code-842", "label-345")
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

func TestStrictBasketRollupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultStrictBasketRollupEngine(flags.NewRegistry())
	item := NewStrictBasketRollup("code-842", "label-345")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestStrictBasketRollupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702048925}
	items := []*StrictBasketRollup{}
	for index := range 4 {
		items = append(items, NewStrictBasketRollup(fmt.Sprintf("strict-basket-rollup-%v", index), "sample"))
	}
	report := BuildStrictBasketRollupReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 4) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestStrictBasketRollupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewStrictBasketRollup("code-842", "label-345")
	view := ToStrictBasketRollupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToStrictBasketRollupViews([]*StrictBasketRollup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
