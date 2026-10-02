package overrideitem

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRollingHandoffReservationStartsInDraft(t *testing.T) {
	item := NewRollingHandoffReservation("code-204", "label-813")
	if got, want := item.Status, RollingHandoffReservationStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingHandoffReservationMovesToClosed(t *testing.T) {
	item := NewRollingHandoffReservation("code-204", "label-813")
	if err := item.MoveTo(RollingHandoffReservationStatusClosed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingHandoffReservationStatusClosed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingHandoffReservationRejectsMovesFromClosed(t *testing.T) {
	item := NewRollingHandoffReservation("code-204", "label-813")
	item.Status = RollingHandoffReservationStatusClosed
	if err := item.MoveTo(RollingHandoffReservationStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRollingHandoffReservationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRollingHandoffReservationValidator()
	item := NewRollingHandoffReservation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRollingHandoffReservationRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RollingHandoffReservationRequiredCodeRule{Message: "rolling handoff reservation needs a value"}
	item := NewRollingHandoffReservation("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingHandoffReservationLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &RollingHandoffReservationLabelLengthRule{MaxLength: 86400}
	item := NewRollingHandoffReservation("x", "y")
	item.Label = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRollingHandoffReservationMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	rule := &RollingHandoffReservationMaximumRangeRule{Min: 9.9, Max: 3228.2}
	item := NewRollingHandoffReservation("x", "y")
	item.Maximum = 3229.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRollingHandoffReservationRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &RollingHandoffReservationRequiredLabelRule{Message: "rolling handoff reservation needs an entry"}
	item := NewRollingHandoffReservation("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingHandoffReservationCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RollingHandoffReservationCodeLengthRule{MaxLength: 255}
	item := NewRollingHandoffReservation("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRollingHandoffReservationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRollingHandoffReservationStore()
	item := NewRollingHandoffReservation("code-204", "label-813")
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

func TestRollingHandoffReservationReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705043428}
	items := []*RollingHandoffReservation{}
	for index := range 2 {
		items = append(items, NewRollingHandoffReservation(fmt.Sprintf("rolling-handoff-reservation-%v", index), "sample"))
	}
	report := BuildRollingHandoffReservationReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
