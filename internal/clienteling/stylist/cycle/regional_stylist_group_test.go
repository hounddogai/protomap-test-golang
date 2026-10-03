package cycle

import (
	"strings"
	"testing"
)

func TestRegionalStylistGroupStartsInDraft(t *testing.T) {
	item := NewRegionalStylistGroup("code-967", "name-974")
	if got, want := item.Status, RegionalStylistGroupStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalStylistGroupMovesToActive(t *testing.T) {
	item := NewRegionalStylistGroup("code-967", "name-974")
	if err := item.MoveTo(RegionalStylistGroupStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalStylistGroupStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalStylistGroupRejectsMovesFromClosed(t *testing.T) {
	item := NewRegionalStylistGroup("code-967", "name-974")
	item.Status = RegionalStylistGroupStatusClosed
	if err := item.MoveTo(RegionalStylistGroupStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryRegionalStylistGroupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRegionalStylistGroupStore()
	item := NewRegionalStylistGroup("code-967", "name-974")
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

func TestRegionalStylistGroupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRegionalStylistGroup("code-967", "name-974")
	view := ToRegionalStylistGroupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRegionalStylistGroupViews([]*RegionalStylistGroup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
