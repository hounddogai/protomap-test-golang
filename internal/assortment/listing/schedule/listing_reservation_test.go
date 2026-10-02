package schedule

import (
	"strings"
	"testing"
)

func TestListingReservationStartsInProposed(t *testing.T) {
	item := NewListingReservation("code-82", "label-218")
	if got, want := item.Status, ListingReservationStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingReservationMovesToRejected(t *testing.T) {
	item := NewListingReservation("code-82", "label-218")
	if err := item.MoveTo(ListingReservationStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingReservationStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingReservationRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewListingReservation("code-82", "label-218")
	item.Status = ListingReservationStatusWithdrawn
	if err := item.MoveTo(ListingReservationStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryListingReservationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryListingReservationStore()
	item := NewListingReservation("code-82", "label-218")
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

func TestListingReservationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewListingReservation("code-82", "label-218")
	view := ToListingReservationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToListingReservationViews([]*ListingReservation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
