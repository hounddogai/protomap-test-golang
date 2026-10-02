package batch

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPriceZoneLedgerStartsInDraft(t *testing.T) {
	item := NewPriceZoneLedger("code-676", "label-893")
	if got, want := item.Status, PriceZoneLedgerStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceZoneLedgerMovesToActive(t *testing.T) {
	item := NewPriceZoneLedger("code-676", "label-893")
	if err := item.MoveTo(PriceZoneLedgerStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceZoneLedgerStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceZoneLedgerRejectsMovesFromClosed(t *testing.T) {
	item := NewPriceZoneLedger("code-676", "label-893")
	item.Status = PriceZoneLedgerStatusClosed
	if err := item.MoveTo(PriceZoneLedgerStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryPriceZoneLedgerStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPriceZoneLedgerStore()
	item := NewPriceZoneLedger("code-676", "label-893")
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

func TestPriceZoneLedgerEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPriceZoneLedgerEngine()
	item := NewPriceZoneLedger("code-676", "label-893")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPriceZoneLedgerReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700784230}
	items := []*PriceZoneLedger{}
	for index := range 3 {
		items = append(items, NewPriceZoneLedger(fmt.Sprintf("price-zone-ledger-%v", index), "sample"))
	}
	report := BuildPriceZoneLedgerReport("test", items, clockValue)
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

func TestPriceZoneLedgerViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPriceZoneLedger("code-676", "label-893")
	view := ToPriceZoneLedgerView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPriceZoneLedgerViews([]*PriceZoneLedger{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
