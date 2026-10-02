package allocationledger

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestTieredAllocationLedgerStartsInDraft(t *testing.T) {
	item := NewTieredAllocationLedger("code-719", "name-109")
	if got, want := item.Status, TieredAllocationLedgerStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTieredAllocationLedgerMovesToPending(t *testing.T) {
	item := NewTieredAllocationLedger("code-719", "name-109")
	if err := item.MoveTo(TieredAllocationLedgerStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TieredAllocationLedgerStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTieredAllocationLedgerRejectsMovesFromClosed(t *testing.T) {
	item := NewTieredAllocationLedger("code-719", "name-109")
	item.Status = TieredAllocationLedgerStatusClosed
	if err := item.MoveTo(TieredAllocationLedgerStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryTieredAllocationLedgerStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTieredAllocationLedgerStore()
	item := NewTieredAllocationLedger("code-719", "name-109")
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

func TestTieredAllocationLedgerEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTieredAllocationLedgerEngine(flags.NewRegistry())
	item := NewTieredAllocationLedger("code-719", "name-109")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTieredAllocationLedgerViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTieredAllocationLedger("code-719", "name-109")
	view := ToTieredAllocationLedgerView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTieredAllocationLedgerViews([]*TieredAllocationLedger{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
