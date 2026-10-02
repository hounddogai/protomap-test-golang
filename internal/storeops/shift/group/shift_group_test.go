package group

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestShiftGroupStartsInCreated(t *testing.T) {
	item := NewShiftGroup("code-897", "title-217")
	if got, want := item.Status, ShiftGroupStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShiftGroupMovesToValidated(t *testing.T) {
	item := NewShiftGroup("code-897", "title-217")
	if err := item.MoveTo(ShiftGroupStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShiftGroupStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShiftGroupRejectsMovesFromRetired(t *testing.T) {
	item := NewShiftGroup("code-897", "title-217")
	item.Status = ShiftGroupStatusRetired
	if err := item.MoveTo(ShiftGroupStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShiftGroupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultShiftGroupEngine(flags.NewRegistry())
	item := NewShiftGroup("code-897", "title-217")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestShiftGroupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewShiftGroup("code-897", "title-217")
	view := ToShiftGroupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToShiftGroupViews([]*ShiftGroup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
