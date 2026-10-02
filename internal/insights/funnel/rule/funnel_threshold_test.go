package rule

import (
	"strings"
	"testing"
)

func TestFunnelThresholdStartsInOpen(t *testing.T) {
	item := NewFunnelThreshold("code-540", "title-677")
	if got, want := item.Status, FunnelThresholdStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFunnelThresholdMovesToResolved(t *testing.T) {
	item := NewFunnelThreshold("code-540", "title-677")
	if err := item.MoveTo(FunnelThresholdStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FunnelThresholdStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFunnelThresholdRejectsMovesFromArchived(t *testing.T) {
	item := NewFunnelThreshold("code-540", "title-677")
	item.Status = FunnelThresholdStatusArchived
	if err := item.MoveTo(FunnelThresholdStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryFunnelThresholdStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFunnelThresholdStore()
	item := NewFunnelThreshold("code-540", "title-677")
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

func TestFunnelThresholdViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFunnelThreshold("code-540", "title-677")
	view := ToFunnelThresholdView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFunnelThresholdViews([]*FunnelThreshold{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
