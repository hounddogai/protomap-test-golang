package draft

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestUpliftDraftStartsInProposed(t *testing.T) {
	item := NewUpliftDraft("code-20", "title-426")
	if got, want := item.Status, UpliftDraftStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestUpliftDraftMovesToApproved(t *testing.T) {
	item := NewUpliftDraft("code-20", "title-426")
	if err := item.MoveTo(UpliftDraftStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, UpliftDraftStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestUpliftDraftRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewUpliftDraft("code-20", "title-426")
	item.Status = UpliftDraftStatusWithdrawn
	if err := item.MoveTo(UpliftDraftStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryUpliftDraftStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryUpliftDraftStore()
	item := NewUpliftDraft("code-20", "title-426")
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

func TestUpliftDraftEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultUpliftDraftEngine(flags.NewRegistry())
	item := NewUpliftDraft("code-20", "title-426")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestUpliftDraftViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewUpliftDraft("code-20", "title-426")
	view := ToUpliftDraftView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToUpliftDraftViews([]*UpliftDraft{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
