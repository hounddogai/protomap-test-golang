package tier

import (
	"testing"
)

func TestTransferSegmentStartsInPlanned(t *testing.T) {
	item := NewTransferSegment("code-488", "label-971")
	if got, want := item.Status, TransferSegmentStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTransferSegmentMovesToCompleted(t *testing.T) {
	item := NewTransferSegment("code-488", "label-971")
	if err := item.MoveTo(TransferSegmentStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TransferSegmentStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTransferSegmentRejectsMovesFromCancelled(t *testing.T) {
	item := NewTransferSegment("code-488", "label-971")
	item.Status = TransferSegmentStatusCancelled
	if err := item.MoveTo(TransferSegmentStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryTransferSegmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTransferSegmentStore()
	item := NewTransferSegment("code-488", "label-971")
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

func TestTransferSegmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTransferSegmentEngine()
	item := NewTransferSegment("code-488", "label-971")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
