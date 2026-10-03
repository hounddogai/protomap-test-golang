package checkpoint

import (
	"testing"
)

func TestMemorySettlementPolicyStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySettlementPolicyStore()
	item := NewSettlementPolicy("code-647", "title-729")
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
