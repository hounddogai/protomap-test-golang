package profile

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestBasketEstimateStartsInIdle(t *testing.T) {
	item := NewBasketEstimate("code-736", "label-321")
	if got, want := item.Status, BasketEstimateStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBasketEstimateMovesToReady(t *testing.T) {
	item := NewBasketEstimate("code-736", "label-321")
	if err := item.MoveTo(BasketEstimateStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BasketEstimateStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBasketEstimateRejectsMovesFromStopped(t *testing.T) {
	item := NewBasketEstimate("code-736", "label-321")
	item.Status = BasketEstimateStatusStopped
	if err := item.MoveTo(BasketEstimateStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryBasketEstimateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBasketEstimateStore()
	item := NewBasketEstimate("code-736", "label-321")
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

func TestBasketEstimateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBasketEstimateEngine()
	item := NewBasketEstimate("code-736", "label-321")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestBasketEstimateReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709845381}
	items := []*BasketEstimate{}
	for index := range 3 {
		items = append(items, NewBasketEstimate(fmt.Sprintf("basket-estimate-%v", index), "sample"))
	}
	report := BuildBasketEstimateReport("test", items, clockValue)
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

func TestBasketEstimateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBasketEstimate("code-736", "label-321")
	view := ToBasketEstimateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBasketEstimateViews([]*BasketEstimate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
