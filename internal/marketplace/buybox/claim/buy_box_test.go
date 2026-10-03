package claim

import (
	"testing"
)

func TestBuyBoxPolicyStartsInPlanned(t *testing.T) {
	item := NewBuyBoxPolicy("code-818", "label-697")
	if got, want := item.Status, BuyBoxPolicyStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBuyBoxPolicyMovesToCancelled(t *testing.T) {
	item := NewBuyBoxPolicy("code-818", "label-697")
	if err := item.MoveTo(BuyBoxPolicyStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BuyBoxPolicyStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBuyBoxPolicyRejectsMovesFromCancelled(t *testing.T) {
	item := NewBuyBoxPolicy("code-818", "label-697")
	item.Status = BuyBoxPolicyStatusCancelled
	if err := item.MoveTo(BuyBoxPolicyStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}
