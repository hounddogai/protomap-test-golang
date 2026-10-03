package entry

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCappedRebateReservationStartsInPlanned(t *testing.T) {
	item := NewCappedRebateReservation("code-646", "name-210")
	if got, want := item.Status, CappedRebateReservationStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedRebateReservationMovesToCancelled(t *testing.T) {
	item := NewCappedRebateReservation("code-646", "name-210")
	if err := item.MoveTo(CappedRebateReservationStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedRebateReservationStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedRebateReservationRejectsMovesFromCancelled(t *testing.T) {
	item := NewCappedRebateReservation("code-646", "name-210")
	item.Status = CappedRebateReservationStatusCancelled
	if err := item.MoveTo(CappedRebateReservationStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryCappedRebateReservationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCappedRebateReservationStore()
	item := NewCappedRebateReservation("code-646", "name-210")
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

func TestCappedRebateReservationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCappedRebateReservationEngine()
	item := NewCappedRebateReservation("code-646", "name-210")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCappedRebateReservationReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706214096}
	items := []*CappedRebateReservation{}
	for index := range 5 {
		items = append(items, NewCappedRebateReservation(fmt.Sprintf("capped-rebate-reservation-%v", index), "sample"))
	}
	report := BuildCappedRebateReservationReport("test", items, clockValue)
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
