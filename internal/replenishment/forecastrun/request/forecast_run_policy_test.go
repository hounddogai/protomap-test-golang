package request

import (
	"strings"
	"testing"
)

func TestMemoryForecastRunPolicyStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryForecastRunPolicyStore()
	item := NewForecastRunPolicy("code-118", "name-564")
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

func TestForecastRunPolicyViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewForecastRunPolicy("code-118", "name-564")
	view := ToForecastRunPolicyView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToForecastRunPolicyViews([]*ForecastRunPolicy{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
