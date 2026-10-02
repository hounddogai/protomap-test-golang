package reservation

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPromoPlanGroupStartsInPlanned(t *testing.T) {
	item := NewPromoPlanGroup("code-807", "label-206")
	if got, want := item.Status, PromoPlanGroupStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPromoPlanGroupMovesToCompleted(t *testing.T) {
	item := NewPromoPlanGroup("code-807", "label-206")
	if err := item.MoveTo(PromoPlanGroupStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PromoPlanGroupStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPromoPlanGroupRejectsMovesFromCancelled(t *testing.T) {
	item := NewPromoPlanGroup("code-807", "label-206")
	item.Status = PromoPlanGroupStatusCancelled
	if err := item.MoveTo(PromoPlanGroupStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryPromoPlanGroupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPromoPlanGroupStore()
	item := NewPromoPlanGroup("code-807", "label-206")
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

func TestPromoPlanGroupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPromoPlanGroupEngine(flags.NewRegistry())
	item := NewPromoPlanGroup("code-807", "label-206")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPromoPlanGroupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPromoPlanGroup("code-807", "label-206")
	view := ToPromoPlanGroupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPromoPlanGroupViews([]*PromoPlanGroup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
