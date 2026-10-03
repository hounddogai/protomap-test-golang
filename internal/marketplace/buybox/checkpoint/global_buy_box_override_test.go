package checkpoint

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestGlobalBuyBoxOverrideStartsInDraft(t *testing.T) {
	item := NewGlobalBuyBoxOverride("code-983", "label-923")
	if got, want := item.Status, GlobalBuyBoxOverrideStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalBuyBoxOverrideMovesToPending(t *testing.T) {
	item := NewGlobalBuyBoxOverride("code-983", "label-923")
	if err := item.MoveTo(GlobalBuyBoxOverrideStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalBuyBoxOverrideStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalBuyBoxOverrideRejectsMovesFromClosed(t *testing.T) {
	item := NewGlobalBuyBoxOverride("code-983", "label-923")
	item.Status = GlobalBuyBoxOverrideStatusClosed
	if err := item.MoveTo(GlobalBuyBoxOverrideStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryGlobalBuyBoxOverrideStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryGlobalBuyBoxOverrideStore()
	item := NewGlobalBuyBoxOverride("code-983", "label-923")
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

func TestGlobalBuyBoxOverrideEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultGlobalBuyBoxOverrideEngine(flags.NewRegistry())
	item := NewGlobalBuyBoxOverride("code-983", "label-923")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestGlobalBuyBoxOverrideViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewGlobalBuyBoxOverride("code-983", "label-923")
	view := ToGlobalBuyBoxOverrideView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToGlobalBuyBoxOverrideViews([]*GlobalBuyBoxOverride{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
