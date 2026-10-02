package schedule

import (
	"testing"
)

func TestCashDrawerAgreementStartsInPlanned(t *testing.T) {
	item := NewCashDrawerAgreement("code-337", "name-211")
	if got, want := item.Status, CashDrawerAgreementStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCashDrawerAgreementMovesToInProgress(t *testing.T) {
	item := NewCashDrawerAgreement("code-337", "name-211")
	if err := item.MoveTo(CashDrawerAgreementStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CashDrawerAgreementStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCashDrawerAgreementRejectsMovesFromCancelled(t *testing.T) {
	item := NewCashDrawerAgreement("code-337", "name-211")
	item.Status = CashDrawerAgreementStatusCancelled
	if err := item.MoveTo(CashDrawerAgreementStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryCashDrawerAgreementStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCashDrawerAgreementStore()
	item := NewCashDrawerAgreement("code-337", "name-211")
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

func TestCashDrawerAgreementEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCashDrawerAgreementEngine()
	item := NewCashDrawerAgreement("code-337", "name-211")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
