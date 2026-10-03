package slot

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPreferenceSlotStartsInNew(t *testing.T) {
	item := NewPreferenceSlot("code-819", "name-760")
	if got, want := item.Status, PreferenceSlotStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPreferenceSlotMovesToQueued(t *testing.T) {
	item := NewPreferenceSlot("code-819", "name-760")
	if err := item.MoveTo(PreferenceSlotStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PreferenceSlotStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPreferenceSlotRejectsMovesFromFailed(t *testing.T) {
	item := NewPreferenceSlot("code-819", "name-760")
	item.Status = PreferenceSlotStatusFailed
	if err := item.MoveTo(PreferenceSlotStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPreferenceSlotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPreferenceSlotEngine(flags.NewRegistry())
	item := NewPreferenceSlot("code-819", "name-760")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPreferenceSlotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPreferenceSlot("code-819", "name-760")
	view := ToPreferenceSlotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPreferenceSlotViews([]*PreferenceSlot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
