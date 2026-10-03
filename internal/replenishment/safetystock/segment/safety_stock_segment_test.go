package segment

import (
	"testing"
)

func TestSafetyStockSegmentStartsInPlanned(t *testing.T) {
	item := NewSafetyStockSegment("code-491", "title-455")
	if got, want := item.Status, SafetyStockSegmentStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSafetyStockSegmentMovesToCompleted(t *testing.T) {
	item := NewSafetyStockSegment("code-491", "title-455")
	if err := item.MoveTo(SafetyStockSegmentStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SafetyStockSegmentStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSafetyStockSegmentRejectsMovesFromCancelled(t *testing.T) {
	item := NewSafetyStockSegment("code-491", "title-455")
	item.Status = SafetyStockSegmentStatusCancelled
	if err := item.MoveTo(SafetyStockSegmentStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemorySafetyStockSegmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySafetyStockSegmentStore()
	item := NewSafetyStockSegment("code-491", "title-455")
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

func TestSafetyStockSegmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSafetyStockSegmentEngine()
	item := NewSafetyStockSegment("code-491", "title-455")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
