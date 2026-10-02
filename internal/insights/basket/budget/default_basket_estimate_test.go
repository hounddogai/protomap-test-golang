package budget

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestDefaultBasketEstimateStartsInRequested(t *testing.T) {
	item := NewDefaultBasketEstimate("code-923", "title-905")
	if got, want := item.Status, DefaultBasketEstimateStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultBasketEstimateMovesToExpired(t *testing.T) {
	item := NewDefaultBasketEstimate("code-923", "title-905")
	if err := item.MoveTo(DefaultBasketEstimateStatusExpired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultBasketEstimateStatusExpired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultBasketEstimateRejectsMovesFromExpired(t *testing.T) {
	item := NewDefaultBasketEstimate("code-923", "title-905")
	item.Status = DefaultBasketEstimateStatusExpired
	if err := item.MoveTo(DefaultBasketEstimateStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryDefaultBasketEstimateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDefaultBasketEstimateStore()
	item := NewDefaultBasketEstimate("code-923", "title-905")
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

func TestDefaultBasketEstimateReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705658894}
	items := []*DefaultBasketEstimate{}
	for index := range 6 {
		items = append(items, NewDefaultBasketEstimate(fmt.Sprintf("default-basket-estimate-%v", index), "sample"))
	}
	report := BuildDefaultBasketEstimateReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 6) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestDefaultBasketEstimateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDefaultBasketEstimate("code-923", "title-905")
	view := ToDefaultBasketEstimateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDefaultBasketEstimateViews([]*DefaultBasketEstimate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
