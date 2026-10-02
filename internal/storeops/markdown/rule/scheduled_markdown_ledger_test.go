package rule

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestScheduledMarkdownLedgerStartsInPlanned(t *testing.T) {
	item := NewScheduledMarkdownLedger("code-440", "title-735")
	if got, want := item.Status, ScheduledMarkdownLedgerStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScheduledMarkdownLedgerMovesToScheduled(t *testing.T) {
	item := NewScheduledMarkdownLedger("code-440", "title-735")
	if err := item.MoveTo(ScheduledMarkdownLedgerStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScheduledMarkdownLedgerStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScheduledMarkdownLedgerRejectsMovesFromCancelled(t *testing.T) {
	item := NewScheduledMarkdownLedger("code-440", "title-735")
	item.Status = ScheduledMarkdownLedgerStatusCancelled
	if err := item.MoveTo(ScheduledMarkdownLedgerStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryScheduledMarkdownLedgerStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScheduledMarkdownLedgerStore()
	item := NewScheduledMarkdownLedger("code-440", "title-735")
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

func TestScheduledMarkdownLedgerEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScheduledMarkdownLedgerEngine(flags.NewRegistry())
	item := NewScheduledMarkdownLedger("code-440", "title-735")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestScheduledMarkdownLedgerViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScheduledMarkdownLedger("code-440", "title-735")
	view := ToScheduledMarkdownLedgerView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScheduledMarkdownLedgerViews([]*ScheduledMarkdownLedger{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
