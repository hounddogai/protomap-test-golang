package exception

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestWeightedHandoffExceptionStartsInIdle(t *testing.T) {
	item := NewWeightedHandoffException("code-597", "name-21")
	if got, want := item.Status, WeightedHandoffExceptionStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedHandoffExceptionMovesToWarming(t *testing.T) {
	item := NewWeightedHandoffException("code-597", "name-21")
	if err := item.MoveTo(WeightedHandoffExceptionStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedHandoffExceptionStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedHandoffExceptionRejectsMovesFromStopped(t *testing.T) {
	item := NewWeightedHandoffException("code-597", "name-21")
	item.Status = WeightedHandoffExceptionStatusStopped
	if err := item.MoveTo(WeightedHandoffExceptionStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWeightedHandoffExceptionEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWeightedHandoffExceptionEngine(flags.NewRegistry())
	item := NewWeightedHandoffException("code-597", "name-21")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestWeightedHandoffExceptionViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewWeightedHandoffException("code-597", "name-21")
	view := ToWeightedHandoffExceptionView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToWeightedHandoffExceptionViews([]*WeightedHandoffException{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
