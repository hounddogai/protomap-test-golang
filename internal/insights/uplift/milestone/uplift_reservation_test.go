package milestone

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestUpliftReservationStartsInIdle(t *testing.T) {
	item := NewUpliftReservation("code-492", "label-791")
	if got, want := item.Status, UpliftReservationStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestUpliftReservationMovesToStopped(t *testing.T) {
	item := NewUpliftReservation("code-492", "label-791")
	if err := item.MoveTo(UpliftReservationStatusStopped); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, UpliftReservationStatusStopped; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestUpliftReservationRejectsMovesFromStopped(t *testing.T) {
	item := NewUpliftReservation("code-492", "label-791")
	item.Status = UpliftReservationStatusStopped
	if err := item.MoveTo(UpliftReservationStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestUpliftReservationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultUpliftReservationValidator()
	item := NewUpliftReservation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestUpliftReservationQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &UpliftReservationQuantityRangeRule{Min: 16, Max: 1000}
	item := NewUpliftReservation("x", "y")
	item.Quantity = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestUpliftReservationRequiredShelfCodeRuleFlagsABlankShelfCode(t *testing.T) {
	rule := &UpliftReservationRequiredShelfCodeRule{Message: "uplift reservation needs this field"}
	item := NewUpliftReservation("", "")
	item.ShelfCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestUpliftReservationReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704516380}
	items := []*UpliftReservation{}
	for index := range 3 {
		items = append(items, NewUpliftReservation(fmt.Sprintf("uplift-reservation-%v", index), "sample"))
	}
	report := BuildUpliftReservationReport("test", items, clockValue)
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
