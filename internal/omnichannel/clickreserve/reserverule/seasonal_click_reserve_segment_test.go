package reserverule

import (
	"strings"
	"testing"
)

func TestSeasonalClickReserveSegmentStartsInCreated(t *testing.T) {
	item := NewSeasonalClickReserveSegment("code-553", "label-969")
	if got, want := item.Status, SeasonalClickReserveSegmentStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSeasonalClickReserveSegmentMovesToRetired(t *testing.T) {
	item := NewSeasonalClickReserveSegment("code-553", "label-969")
	if err := item.MoveTo(SeasonalClickReserveSegmentStatusRetired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SeasonalClickReserveSegmentStatusRetired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSeasonalClickReserveSegmentRejectsMovesFromRetired(t *testing.T) {
	item := NewSeasonalClickReserveSegment("code-553", "label-969")
	item.Status = SeasonalClickReserveSegmentStatusRetired
	if err := item.MoveTo(SeasonalClickReserveSegmentStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemorySeasonalClickReserveSegmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySeasonalClickReserveSegmentStore()
	item := NewSeasonalClickReserveSegment("code-553", "label-969")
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

func TestSeasonalClickReserveSegmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSeasonalClickReserveSegment("code-553", "label-969")
	view := ToSeasonalClickReserveSegmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSeasonalClickReserveSegmentViews([]*SeasonalClickReserveSegment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
