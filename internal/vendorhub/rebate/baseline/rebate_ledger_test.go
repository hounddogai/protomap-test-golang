package baseline

import (
	"testing"
)

func TestRebateLedgerStartsInCreated(t *testing.T) {
	item := NewRebateLedger("code-601", "name-512")
	if got, want := item.Status, RebateLedgerStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRebateLedgerMovesToValidated(t *testing.T) {
	item := NewRebateLedger("code-601", "name-512")
	if err := item.MoveTo(RebateLedgerStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RebateLedgerStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRebateLedgerRejectsMovesFromRetired(t *testing.T) {
	item := NewRebateLedger("code-601", "name-512")
	item.Status = RebateLedgerStatusRetired
	if err := item.MoveTo(RebateLedgerStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryRebateLedgerStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRebateLedgerStore()
	item := NewRebateLedger("code-601", "name-512")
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
