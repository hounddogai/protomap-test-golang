package clearancepolicy

import (
	"strings"
	"testing"
)

func TestMemoryManualClearancePolicyStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryManualClearancePolicyStore()
	item := NewManualClearancePolicy("code-382", "title-988")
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

func TestManualClearancePolicyViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewManualClearancePolicy("code-382", "title-988")
	view := ToManualClearancePolicyView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToManualClearancePolicyViews([]*ManualClearancePolicy{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
