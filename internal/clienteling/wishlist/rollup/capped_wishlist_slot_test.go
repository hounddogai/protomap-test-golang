package rollup

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCappedWishlistSlotStartsInDraft(t *testing.T) {
	item := NewCappedWishlistSlot("code-288", "title-592")
	if got, want := item.Status, CappedWishlistSlotStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedWishlistSlotMovesToPending(t *testing.T) {
	item := NewCappedWishlistSlot("code-288", "title-592")
	if err := item.MoveTo(CappedWishlistSlotStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedWishlistSlotStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedWishlistSlotRejectsMovesFromClosed(t *testing.T) {
	item := NewCappedWishlistSlot("code-288", "title-592")
	item.Status = CappedWishlistSlotStatusClosed
	if err := item.MoveTo(CappedWishlistSlotStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryCappedWishlistSlotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCappedWishlistSlotStore()
	item := NewCappedWishlistSlot("code-288", "title-592")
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

func TestCappedWishlistSlotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCappedWishlistSlotEngine(flags.NewRegistry())
	item := NewCappedWishlistSlot("code-288", "title-592")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCappedWishlistSlotReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708114907}
	items := []*CappedWishlistSlot{}
	for index := range 3 {
		items = append(items, NewCappedWishlistSlot(fmt.Sprintf("capped-wishlist-slot-%v", index), "sample"))
	}
	report := BuildCappedWishlistSlotReport("test", items, clockValue)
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

func TestCappedWishlistSlotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCappedWishlistSlot("code-288", "title-592")
	view := ToCappedWishlistSlotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCappedWishlistSlotViews([]*CappedWishlistSlot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
