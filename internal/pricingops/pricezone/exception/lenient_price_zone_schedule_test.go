package exception

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLenientPriceZoneScheduleStartsInIdle(t *testing.T) {
	item := NewLenientPriceZoneSchedule("code-140", "label-894")
	if got, want := item.Status, LenientPriceZoneScheduleStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLenientPriceZoneScheduleMovesToDraining(t *testing.T) {
	item := NewLenientPriceZoneSchedule("code-140", "label-894")
	if err := item.MoveTo(LenientPriceZoneScheduleStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LenientPriceZoneScheduleStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLenientPriceZoneScheduleRejectsMovesFromStopped(t *testing.T) {
	item := NewLenientPriceZoneSchedule("code-140", "label-894")
	item.Status = LenientPriceZoneScheduleStatusStopped
	if err := item.MoveTo(LenientPriceZoneScheduleStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLenientPriceZoneScheduleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLenientPriceZoneScheduleEngine(flags.NewRegistry())
	item := NewLenientPriceZoneSchedule("code-140", "label-894")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLenientPriceZoneScheduleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLenientPriceZoneSchedule("code-140", "label-894")
	view := ToLenientPriceZoneScheduleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLenientPriceZoneScheduleViews([]*LenientPriceZoneSchedule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
