package quota

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAdaptiveAppointmentGroupStartsInIdle(t *testing.T) {
	item := NewAdaptiveAppointmentGroup("code-341", "title-878")
	if got, want := item.Status, AdaptiveAppointmentGroupStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptiveAppointmentGroupMovesToReady(t *testing.T) {
	item := NewAdaptiveAppointmentGroup("code-341", "title-878")
	if err := item.MoveTo(AdaptiveAppointmentGroupStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptiveAppointmentGroupStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptiveAppointmentGroupRejectsMovesFromStopped(t *testing.T) {
	item := NewAdaptiveAppointmentGroup("code-341", "title-878")
	item.Status = AdaptiveAppointmentGroupStatusStopped
	if err := item.MoveTo(AdaptiveAppointmentGroupStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryAdaptiveAppointmentGroupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAdaptiveAppointmentGroupStore()
	item := NewAdaptiveAppointmentGroup("code-341", "title-878")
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

func TestAdaptiveAppointmentGroupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708555178}
	items := []*AdaptiveAppointmentGroup{}
	for index := range 5 {
		items = append(items, NewAdaptiveAppointmentGroup(fmt.Sprintf("adaptive-appointment-group-%v", index), "sample"))
	}
	report := BuildAdaptiveAppointmentGroupReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 5) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
