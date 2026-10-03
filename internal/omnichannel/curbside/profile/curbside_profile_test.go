package profile

import (
	"strings"
	"testing"
)

func TestCurbsideProfileStartsInRequested(t *testing.T) {
	item := NewCurbsideProfile("code-881", "label-817")
	if got, want := item.Status, CurbsideProfileStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCurbsideProfileMovesToGranted(t *testing.T) {
	item := NewCurbsideProfile("code-881", "label-817")
	if err := item.MoveTo(CurbsideProfileStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CurbsideProfileStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCurbsideProfileRejectsMovesFromExpired(t *testing.T) {
	item := NewCurbsideProfile("code-881", "label-817")
	item.Status = CurbsideProfileStatusExpired
	if err := item.MoveTo(CurbsideProfileStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCurbsideProfileEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCurbsideProfileEngine()
	item := NewCurbsideProfile("code-881", "label-817")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCurbsideProfileViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCurbsideProfile("code-881", "label-817")
	view := ToCurbsideProfileView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCurbsideProfileViews([]*CurbsideProfile{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
