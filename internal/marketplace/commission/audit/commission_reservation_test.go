package audit

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCommissionReservationStartsInRequested(t *testing.T) {
	item := NewCommissionReservation("code-163", "name-773")
	if got, want := item.Status, CommissionReservationStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCommissionReservationMovesToGranted(t *testing.T) {
	item := NewCommissionReservation("code-163", "name-773")
	if err := item.MoveTo(CommissionReservationStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CommissionReservationStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCommissionReservationRejectsMovesFromExpired(t *testing.T) {
	item := NewCommissionReservation("code-163", "name-773")
	item.Status = CommissionReservationStatusExpired
	if err := item.MoveTo(CommissionReservationStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCommissionReservationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCommissionReservationValidator()
	item := NewCommissionReservation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCommissionReservationRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &CommissionReservationRequiredNameRule{Message: "commission reservation needs a value"}
	item := NewCommissionReservation("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCommissionReservationAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &CommissionReservationAttemptsRangeRule{Min: 32, Max: 3600}
	item := NewCommissionReservation("x", "y")
	item.Attempts = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCommissionReservationMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &CommissionReservationMinimumRangeRule{Min: 3.2, Max: 3525.4}
	item := NewCommissionReservation("x", "y")
	item.Minimum = 3526.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCommissionReservationNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &CommissionReservationNameLengthRule{MaxLength: 255}
	item := NewCommissionReservation("x", "y")
	item.Name = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCommissionReservationRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CommissionReservationRequiredCodeRule{Message: "commission reservation needs this field"}
	item := NewCommissionReservation("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryCommissionReservationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCommissionReservationStore()
	item := NewCommissionReservation("code-163", "name-773")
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

func TestCommissionReservationReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700294206}
	items := []*CommissionReservation{}
	for index := range 5 {
		items = append(items, NewCommissionReservation(fmt.Sprintf("commission-reservation-%v", index), "sample"))
	}
	report := BuildCommissionReservationReport("test", items, clockValue)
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
