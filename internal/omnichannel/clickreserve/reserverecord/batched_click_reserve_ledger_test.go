package reserverecord

import (
	"testing"
)

func TestBatchedClickReserveLedgerStartsInRequested(t *testing.T) {
	item := NewBatchedClickReserveLedger("code-658", "name-889")
	if got, want := item.Status, BatchedClickReserveLedgerStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBatchedClickReserveLedgerMovesToExpired(t *testing.T) {
	item := NewBatchedClickReserveLedger("code-658", "name-889")
	if err := item.MoveTo(BatchedClickReserveLedgerStatusExpired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BatchedClickReserveLedgerStatusExpired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBatchedClickReserveLedgerRejectsMovesFromExpired(t *testing.T) {
	item := NewBatchedClickReserveLedger("code-658", "name-889")
	item.Status = BatchedClickReserveLedgerStatusExpired
	if err := item.MoveTo(BatchedClickReserveLedgerStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryBatchedClickReserveLedgerStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBatchedClickReserveLedgerStore()
	item := NewBatchedClickReserveLedger("code-658", "name-889")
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
