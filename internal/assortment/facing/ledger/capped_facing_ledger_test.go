package ledger

import (
	"strings"
	"testing"
)

func TestCappedFacingLedgerStartsInIdle(t *testing.T) {
	item := NewCappedFacingLedger("code-334", "title-269")
	if got, want := item.Status, CappedFacingLedgerStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedFacingLedgerMovesToStopped(t *testing.T) {
	item := NewCappedFacingLedger("code-334", "title-269")
	if err := item.MoveTo(CappedFacingLedgerStatusStopped); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedFacingLedgerStatusStopped; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedFacingLedgerRejectsMovesFromStopped(t *testing.T) {
	item := NewCappedFacingLedger("code-334", "title-269")
	item.Status = CappedFacingLedgerStatusStopped
	if err := item.MoveTo(CappedFacingLedgerStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryCappedFacingLedgerStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCappedFacingLedgerStore()
	item := NewCappedFacingLedger("code-334", "title-269")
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

func TestCappedFacingLedgerViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCappedFacingLedger("code-334", "title-269")
	view := ToCappedFacingLedgerView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCappedFacingLedgerViews([]*CappedFacingLedger{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
