package shiftgroup

import (
	"strings"
	"testing"
)

func TestShiftSegmentStartsInRequested(t *testing.T) {
	item := NewShiftSegment("code-815", "name-746")
	if got, want := item.Status, ShiftSegmentStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShiftSegmentMovesToRevoked(t *testing.T) {
	item := NewShiftSegment("code-815", "name-746")
	if err := item.MoveTo(ShiftSegmentStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShiftSegmentStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShiftSegmentRejectsMovesFromExpired(t *testing.T) {
	item := NewShiftSegment("code-815", "name-746")
	item.Status = ShiftSegmentStatusExpired
	if err := item.MoveTo(ShiftSegmentStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShiftSegmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewShiftSegment("code-815", "name-746")
	view := ToShiftSegmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToShiftSegmentViews([]*ShiftSegment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
