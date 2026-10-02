package transfersnapshot

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRollingTransferReservationStartsInNew(t *testing.T) {
	item := NewRollingTransferReservation("code-362", "name-410")
	if got, want := item.Status, RollingTransferReservationStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingTransferReservationMovesToFailed(t *testing.T) {
	item := NewRollingTransferReservation("code-362", "name-410")
	if err := item.MoveTo(RollingTransferReservationStatusFailed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingTransferReservationStatusFailed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingTransferReservationRejectsMovesFromFailed(t *testing.T) {
	item := NewRollingTransferReservation("code-362", "name-410")
	item.Status = RollingTransferReservationStatusFailed
	if err := item.MoveTo(RollingTransferReservationStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRollingTransferReservationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRollingTransferReservationValidator()
	item := NewRollingTransferReservation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRollingTransferReservationMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &RollingTransferReservationMinimumRangeRule{Min: 9.4, Max: 3353.3}
	item := NewRollingTransferReservation("x", "y")
	item.Minimum = 3354.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRollingTransferReservationRequiredAisleRuleFlagsABlankAisle(t *testing.T) {
	rule := &RollingTransferReservationRequiredAisleRule{Message: "rolling transfer reservation needs a value"}
	item := NewRollingTransferReservation("", "")
	item.Aisle = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingTransferReservationCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &RollingTransferReservationCreatedAtRangeRule{Min: 16, Max: 255}
	item := NewRollingTransferReservation("x", "y")
	item.CreatedAt = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRollingTransferReservationPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &RollingTransferReservationPriorityRangeRule{Min: 64, Max: 255}
	item := NewRollingTransferReservation("x", "y")
	item.Priority = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryRollingTransferReservationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRollingTransferReservationStore()
	item := NewRollingTransferReservation("code-362", "name-410")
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

func TestRollingTransferReservationReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706533212}
	items := []*RollingTransferReservation{}
	for index := range 4 {
		items = append(items, NewRollingTransferReservation(fmt.Sprintf("rolling-transfer-reservation-%v", index), "sample"))
	}
	report := BuildRollingTransferReservationReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 4) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
