package rule

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLenientPromoPlanAuditStartsInIdle(t *testing.T) {
	item := NewLenientPromoPlanAudit("code-398", "label-407")
	if got, want := item.Status, LenientPromoPlanAuditStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLenientPromoPlanAuditMovesToDraining(t *testing.T) {
	item := NewLenientPromoPlanAudit("code-398", "label-407")
	if err := item.MoveTo(LenientPromoPlanAuditStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LenientPromoPlanAuditStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLenientPromoPlanAuditRejectsMovesFromStopped(t *testing.T) {
	item := NewLenientPromoPlanAudit("code-398", "label-407")
	item.Status = LenientPromoPlanAuditStatusStopped
	if err := item.MoveTo(LenientPromoPlanAuditStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryLenientPromoPlanAuditStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLenientPromoPlanAuditStore()
	item := NewLenientPromoPlanAudit("code-398", "label-407")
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

func TestLenientPromoPlanAuditEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLenientPromoPlanAuditEngine(flags.NewRegistry())
	item := NewLenientPromoPlanAudit("code-398", "label-407")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLenientPromoPlanAuditViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLenientPromoPlanAudit("code-398", "label-407")
	view := ToLenientPromoPlanAuditView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLenientPromoPlanAuditViews([]*LenientPromoPlanAudit{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
