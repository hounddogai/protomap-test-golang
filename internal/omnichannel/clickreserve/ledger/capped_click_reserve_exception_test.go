package ledger

import (
	"testing"
)

func TestCappedClickReserveExceptionStartsInRequested(t *testing.T) {
	item := NewCappedClickReserveException("code-396", "label-448")
	if got, want := item.Status, CappedClickReserveExceptionStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedClickReserveExceptionMovesToRevoked(t *testing.T) {
	item := NewCappedClickReserveException("code-396", "label-448")
	if err := item.MoveTo(CappedClickReserveExceptionStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedClickReserveExceptionStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedClickReserveExceptionRejectsMovesFromExpired(t *testing.T) {
	item := NewCappedClickReserveException("code-396", "label-448")
	item.Status = CappedClickReserveExceptionStatusExpired
	if err := item.MoveTo(CappedClickReserveExceptionStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryCappedClickReserveExceptionStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCappedClickReserveExceptionStore()
	item := NewCappedClickReserveException("code-396", "label-448")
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
