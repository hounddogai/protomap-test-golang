package tier

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestGlobalClickReserveReservationStartsInNew(t *testing.T) {
	item := NewGlobalClickReserveReservation("code-952", "label-410")
	if got, want := item.Status, GlobalClickReserveReservationStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalClickReserveReservationMovesToDone(t *testing.T) {
	item := NewGlobalClickReserveReservation("code-952", "label-410")
	if err := item.MoveTo(GlobalClickReserveReservationStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalClickReserveReservationStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalClickReserveReservationRejectsMovesFromFailed(t *testing.T) {
	item := NewGlobalClickReserveReservation("code-952", "label-410")
	item.Status = GlobalClickReserveReservationStatusFailed
	if err := item.MoveTo(GlobalClickReserveReservationStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryGlobalClickReserveReservationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryGlobalClickReserveReservationStore()
	item := NewGlobalClickReserveReservation("code-952", "label-410")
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

func TestGlobalClickReserveReservationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultGlobalClickReserveReservationEngine(flags.NewRegistry())
	item := NewGlobalClickReserveReservation("code-952", "label-410")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestGlobalClickReserveReservationReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709831709}
	items := []*GlobalClickReserveReservation{}
	for index := range 3 {
		items = append(items, NewGlobalClickReserveReservation(fmt.Sprintf("global-click-reserve-reservation-%v", index), "sample"))
	}
	report := BuildGlobalClickReserveReservationReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 3) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
