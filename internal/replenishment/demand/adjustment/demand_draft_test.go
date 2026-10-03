package adjustment

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDemandDraftStartsInNew(t *testing.T) {
	item := NewDemandDraft("code-123", "label-981")
	if got, want := item.Status, DemandDraftStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDemandDraftMovesToRunning(t *testing.T) {
	item := NewDemandDraft("code-123", "label-981")
	if err := item.MoveTo(DemandDraftStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DemandDraftStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDemandDraftRejectsMovesFromFailed(t *testing.T) {
	item := NewDemandDraft("code-123", "label-981")
	item.Status = DemandDraftStatusFailed
	if err := item.MoveTo(DemandDraftStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryDemandDraftStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDemandDraftStore()
	item := NewDemandDraft("code-123", "label-981")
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

func TestDemandDraftEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDemandDraftEngine(flags.NewRegistry())
	item := NewDemandDraft("code-123", "label-981")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDemandDraftViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDemandDraft("code-123", "label-981")
	view := ToDemandDraftView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDemandDraftViews([]*DemandDraft{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
