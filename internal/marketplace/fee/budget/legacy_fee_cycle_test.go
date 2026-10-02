package budget

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLegacyFeeCycleStartsInRequested(t *testing.T) {
	item := NewLegacyFeeCycle("code-808", "label-667")
	if got, want := item.Status, LegacyFeeCycleStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLegacyFeeCycleMovesToGranted(t *testing.T) {
	item := NewLegacyFeeCycle("code-808", "label-667")
	if err := item.MoveTo(LegacyFeeCycleStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LegacyFeeCycleStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLegacyFeeCycleRejectsMovesFromExpired(t *testing.T) {
	item := NewLegacyFeeCycle("code-808", "label-667")
	item.Status = LegacyFeeCycleStatusExpired
	if err := item.MoveTo(LegacyFeeCycleStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLegacyFeeCycleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLegacyFeeCycleEngine(flags.NewRegistry())
	item := NewLegacyFeeCycle("code-808", "label-667")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLegacyFeeCycleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLegacyFeeCycle("code-808", "label-667")
	view := ToLegacyFeeCycleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLegacyFeeCycleViews([]*LegacyFeeCycle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
