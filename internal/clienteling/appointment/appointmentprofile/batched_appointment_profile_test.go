package appointmentprofile

import (
	"strings"
	"testing"
)

func TestBatchedAppointmentProfileStartsInIdle(t *testing.T) {
	item := NewBatchedAppointmentProfile("code-896", "title-533")
	if got, want := item.Status, BatchedAppointmentProfileStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBatchedAppointmentProfileMovesToWarming(t *testing.T) {
	item := NewBatchedAppointmentProfile("code-896", "title-533")
	if err := item.MoveTo(BatchedAppointmentProfileStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BatchedAppointmentProfileStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBatchedAppointmentProfileRejectsMovesFromStopped(t *testing.T) {
	item := NewBatchedAppointmentProfile("code-896", "title-533")
	item.Status = BatchedAppointmentProfileStatusStopped
	if err := item.MoveTo(BatchedAppointmentProfileStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryBatchedAppointmentProfileStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBatchedAppointmentProfileStore()
	item := NewBatchedAppointmentProfile("code-896", "title-533")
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

func TestBatchedAppointmentProfileViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBatchedAppointmentProfile("code-896", "title-533")
	view := ToBatchedAppointmentProfileView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBatchedAppointmentProfileViews([]*BatchedAppointmentProfile{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
