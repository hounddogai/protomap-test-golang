package profile

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFeeAuditStartsInCreated(t *testing.T) {
	item := NewFeeAudit("code-504", "title-312")
	if got, want := item.Status, FeeAuditStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFeeAuditMovesToRetired(t *testing.T) {
	item := NewFeeAudit("code-504", "title-312")
	if err := item.MoveTo(FeeAuditStatusRetired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FeeAuditStatusRetired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFeeAuditRejectsMovesFromRetired(t *testing.T) {
	item := NewFeeAudit("code-504", "title-312")
	item.Status = FeeAuditStatusRetired
	if err := item.MoveTo(FeeAuditStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryFeeAuditStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFeeAuditStore()
	item := NewFeeAudit("code-504", "title-312")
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

func TestFeeAuditEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFeeAuditEngine(flags.NewRegistry())
	item := NewFeeAudit("code-504", "title-312")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFeeAuditViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFeeAudit("code-504", "title-312")
	view := ToFeeAuditView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFeeAuditViews([]*FeeAudit{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
