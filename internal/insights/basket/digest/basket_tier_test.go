package digest

import (
	"testing"
)

func TestBasketTierStartsInIdle(t *testing.T) {
	item := NewBasketTier("code-919", "name-228")
	if got, want := item.Status, BasketTierStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBasketTierMovesToReady(t *testing.T) {
	item := NewBasketTier("code-919", "name-228")
	if err := item.MoveTo(BasketTierStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BasketTierStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBasketTierRejectsMovesFromStopped(t *testing.T) {
	item := NewBasketTier("code-919", "name-228")
	item.Status = BasketTierStatusStopped
	if err := item.MoveTo(BasketTierStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}
