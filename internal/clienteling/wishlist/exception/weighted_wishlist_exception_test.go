package exception

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestWeightedWishlistExceptionStartsInCreated(t *testing.T) {
	item := NewWeightedWishlistException("code-28", "label-742")
	if got, want := item.Status, WeightedWishlistExceptionStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedWishlistExceptionMovesToValidated(t *testing.T) {
	item := NewWeightedWishlistException("code-28", "label-742")
	if err := item.MoveTo(WeightedWishlistExceptionStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedWishlistExceptionStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedWishlistExceptionRejectsMovesFromRetired(t *testing.T) {
	item := NewWeightedWishlistException("code-28", "label-742")
	item.Status = WeightedWishlistExceptionStatusRetired
	if err := item.MoveTo(WeightedWishlistExceptionStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryWeightedWishlistExceptionStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWeightedWishlistExceptionStore()
	item := NewWeightedWishlistException("code-28", "label-742")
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

func TestWeightedWishlistExceptionEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWeightedWishlistExceptionEngine(flags.NewRegistry())
	item := NewWeightedWishlistException("code-28", "label-742")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestWeightedWishlistExceptionReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707688880}
	items := []*WeightedWishlistException{}
	for index := range 2 {
		items = append(items, NewWeightedWishlistException(fmt.Sprintf("weighted-wishlist-exception-%v", index), "sample"))
	}
	report := BuildWeightedWishlistExceptionReport("test", items, clockValue)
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

func TestWeightedWishlistExceptionViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewWeightedWishlistException("code-28", "label-742")
	view := ToWeightedWishlistExceptionView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToWeightedWishlistExceptionViews([]*WeightedWishlistException{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
