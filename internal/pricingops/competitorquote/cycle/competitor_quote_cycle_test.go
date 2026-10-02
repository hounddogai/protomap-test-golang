package cycle

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCompetitorQuoteCycleStartsInDraft(t *testing.T) {
	item := NewCompetitorQuoteCycle("code-165", "name-905")
	if got, want := item.Status, CompetitorQuoteCycleStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCompetitorQuoteCycleMovesToActive(t *testing.T) {
	item := NewCompetitorQuoteCycle("code-165", "name-905")
	if err := item.MoveTo(CompetitorQuoteCycleStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CompetitorQuoteCycleStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteCycleRejectsMovesFromClosed(t *testing.T) {
	item := NewCompetitorQuoteCycle("code-165", "name-905")
	item.Status = CompetitorQuoteCycleStatusClosed
	if err := item.MoveTo(CompetitorQuoteCycleStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryCompetitorQuoteCycleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCompetitorQuoteCycleStore()
	item := NewCompetitorQuoteCycle("code-165", "name-905")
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

func TestCompetitorQuoteCycleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCompetitorQuoteCycleEngine(flags.NewRegistry())
	item := NewCompetitorQuoteCycle("code-165", "name-905")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCompetitorQuoteCycleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCompetitorQuoteCycle("code-165", "name-905")
	view := ToCompetitorQuoteCycleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCompetitorQuoteCycleViews([]*CompetitorQuoteCycle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
