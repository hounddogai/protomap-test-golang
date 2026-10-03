package tiertemplate

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPendingSellerTierAgreementStartsInIdle(t *testing.T) {
	item := NewPendingSellerTierAgreement("code-358", "label-779")
	if got, want := item.Status, PendingSellerTierAgreementStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPendingSellerTierAgreementMovesToReady(t *testing.T) {
	item := NewPendingSellerTierAgreement("code-358", "label-779")
	if err := item.MoveTo(PendingSellerTierAgreementStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PendingSellerTierAgreementStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPendingSellerTierAgreementRejectsMovesFromStopped(t *testing.T) {
	item := NewPendingSellerTierAgreement("code-358", "label-779")
	item.Status = PendingSellerTierAgreementStatusStopped
	if err := item.MoveTo(PendingSellerTierAgreementStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryPendingSellerTierAgreementStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPendingSellerTierAgreementStore()
	item := NewPendingSellerTierAgreement("code-358", "label-779")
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

func TestPendingSellerTierAgreementEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPendingSellerTierAgreementEngine(flags.NewRegistry())
	item := NewPendingSellerTierAgreement("code-358", "label-779")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
