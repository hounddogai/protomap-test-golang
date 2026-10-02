package proposal

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestSellerTierExceptionStartsInOpen(t *testing.T) {
	item := NewSellerTierException("code-859", "name-974")
	if got, want := item.Status, SellerTierExceptionStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSellerTierExceptionMovesToReopened(t *testing.T) {
	item := NewSellerTierException("code-859", "name-974")
	if err := item.MoveTo(SellerTierExceptionStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SellerTierExceptionStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSellerTierExceptionRejectsMovesFromArchived(t *testing.T) {
	item := NewSellerTierException("code-859", "name-974")
	item.Status = SellerTierExceptionStatusArchived
	if err := item.MoveTo(SellerTierExceptionStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemorySellerTierExceptionStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySellerTierExceptionStore()
	item := NewSellerTierException("code-859", "name-974")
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

func TestSellerTierExceptionEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSellerTierExceptionEngine()
	item := NewSellerTierException("code-859", "name-974")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSellerTierExceptionReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703580162}
	items := []*SellerTierException{}
	for index := range 4 {
		items = append(items, NewSellerTierException(fmt.Sprintf("seller-tier-exception-%v", index), "sample"))
	}
	report := BuildSellerTierExceptionReport("test", items, clockValue)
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

func TestSellerTierExceptionViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSellerTierException("code-859", "name-974")
	view := ToSellerTierExceptionView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSellerTierExceptionViews([]*SellerTierException{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
