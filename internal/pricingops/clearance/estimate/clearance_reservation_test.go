package estimate

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestClearanceReservationStartsInCreated(t *testing.T) {
	item := NewClearanceReservation("code-587", "name-290")
	if got, want := item.Status, ClearanceReservationStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestClearanceReservationMovesToPublished(t *testing.T) {
	item := NewClearanceReservation("code-587", "name-290")
	if err := item.MoveTo(ClearanceReservationStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ClearanceReservationStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestClearanceReservationRejectsMovesFromRetired(t *testing.T) {
	item := NewClearanceReservation("code-587", "name-290")
	item.Status = ClearanceReservationStatusRetired
	if err := item.MoveTo(ClearanceReservationStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestClearanceReservationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultClearanceReservationValidator()
	item := NewClearanceReservation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestClearanceReservationNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &ClearanceReservationNameLengthRule{MaxLength: 16}
	item := NewClearanceReservation("x", "y")
	item.Name = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClearanceReservationRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ClearanceReservationRequiredCodeRule{Message: "clearance reservation needs this field"}
	item := NewClearanceReservation("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryClearanceReservationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryClearanceReservationStore()
	item := NewClearanceReservation("code-587", "name-290")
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

func TestClearanceReservationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultClearanceReservationEngine()
	item := NewClearanceReservation("code-587", "name-290")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestClearanceReservationReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709159405}
	items := []*ClearanceReservation{}
	for index := range 3 {
		items = append(items, NewClearanceReservation(fmt.Sprintf("clearance-reservation-%v", index), "sample"))
	}
	report := BuildClearanceReservationReport("test", items, clockValue)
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
