package draft

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPrimaryAppointmentBundleStartsInCreated(t *testing.T) {
	item := NewPrimaryAppointmentBundle("code-12", "name-285")
	if got, want := item.Status, PrimaryAppointmentBundleStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryAppointmentBundleMovesToPublished(t *testing.T) {
	item := NewPrimaryAppointmentBundle("code-12", "name-285")
	if err := item.MoveTo(PrimaryAppointmentBundleStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryAppointmentBundleStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryAppointmentBundleRejectsMovesFromRetired(t *testing.T) {
	item := NewPrimaryAppointmentBundle("code-12", "name-285")
	item.Status = PrimaryAppointmentBundleStatusRetired
	if err := item.MoveTo(PrimaryAppointmentBundleStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryPrimaryAppointmentBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPrimaryAppointmentBundleStore()
	item := NewPrimaryAppointmentBundle("code-12", "name-285")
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

func TestPrimaryAppointmentBundleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPrimaryAppointmentBundleEngine(flags.NewRegistry())
	item := NewPrimaryAppointmentBundle("code-12", "name-285")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPrimaryAppointmentBundleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPrimaryAppointmentBundle("code-12", "name-285")
	view := ToPrimaryAppointmentBundleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPrimaryAppointmentBundleViews([]*PrimaryAppointmentBundle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
