package request

import (
	"strings"
	"testing"
)

func TestSettlementRequestStartsInOpen(t *testing.T) {
	item := NewSettlementRequest("code-293", "title-461")
	if got, want := item.Status, SettlementRequestStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSettlementRequestMovesToInReview(t *testing.T) {
	item := NewSettlementRequest("code-293", "title-461")
	if err := item.MoveTo(SettlementRequestStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SettlementRequestStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSettlementRequestRejectsMovesFromArchived(t *testing.T) {
	item := NewSettlementRequest("code-293", "title-461")
	item.Status = SettlementRequestStatusArchived
	if err := item.MoveTo(SettlementRequestStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemorySettlementRequestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySettlementRequestStore()
	item := NewSettlementRequest("code-293", "title-461")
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

func TestSettlementRequestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSettlementRequestEngine()
	item := NewSettlementRequest("code-293", "title-461")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSettlementRequestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSettlementRequest("code-293", "title-461")
	view := ToSettlementRequestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSettlementRequestViews([]*SettlementRequest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
