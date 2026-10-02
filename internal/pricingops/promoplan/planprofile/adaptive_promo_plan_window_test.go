package planprofile

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAdaptivePromoPlanWindowStartsInDraft(t *testing.T) {
	item := NewAdaptivePromoPlanWindow("code-837", "label-426")
	if got, want := item.Status, AdaptivePromoPlanWindowStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptivePromoPlanWindowMovesToPending(t *testing.T) {
	item := NewAdaptivePromoPlanWindow("code-837", "label-426")
	if err := item.MoveTo(AdaptivePromoPlanWindowStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptivePromoPlanWindowStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptivePromoPlanWindowRejectsMovesFromClosed(t *testing.T) {
	item := NewAdaptivePromoPlanWindow("code-837", "label-426")
	item.Status = AdaptivePromoPlanWindowStatusClosed
	if err := item.MoveTo(AdaptivePromoPlanWindowStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAdaptivePromoPlanWindowEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAdaptivePromoPlanWindowEngine(flags.NewRegistry())
	item := NewAdaptivePromoPlanWindow("code-837", "label-426")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAdaptivePromoPlanWindowViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAdaptivePromoPlanWindow("code-837", "label-426")
	view := ToAdaptivePromoPlanWindowView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAdaptivePromoPlanWindowViews([]*AdaptivePromoPlanWindow{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
