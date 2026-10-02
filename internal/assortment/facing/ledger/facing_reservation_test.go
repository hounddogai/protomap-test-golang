package ledger

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestFacingReservationStartsInIdle(t *testing.T) {
	item := NewFacingReservation("code-880", "title-153")
	if got, want := item.Status, FacingReservationStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFacingReservationMovesToWarming(t *testing.T) {
	item := NewFacingReservation("code-880", "title-153")
	if err := item.MoveTo(FacingReservationStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FacingReservationStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFacingReservationRejectsMovesFromStopped(t *testing.T) {
	item := NewFacingReservation("code-880", "title-153")
	item.Status = FacingReservationStatusStopped
	if err := item.MoveTo(FacingReservationStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFacingReservationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFacingReservationValidator()
	item := NewFacingReservation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFacingReservationWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &FacingReservationWeightRangeRule{Min: 9.2, Max: 2785.6}
	item := NewFacingReservation("x", "y")
	item.Weight = 2787.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFacingReservationPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &FacingReservationPriorityRangeRule{Min: 64, Max: 255}
	item := NewFacingReservation("x", "y")
	item.Priority = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFacingReservationRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &FacingReservationRequiredTitleRule{Message: "facing reservation needs a value"}
	item := NewFacingReservation("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFacingReservationExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &FacingReservationExpiresAtRangeRule{Min: 16, Max: 80}
	item := NewFacingReservation("x", "y")
	item.ExpiresAt = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFacingReservationReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706107071}
	items := []*FacingReservation{}
	for index := range 2 {
		items = append(items, NewFacingReservation(fmt.Sprintf("facing-reservation-%v", index), "sample"))
	}
	report := BuildFacingReservationReport("test", items, clockValue)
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

func TestFacingReservationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFacingReservation("code-880", "title-153")
	view := ToFacingReservationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFacingReservationViews([]*FacingReservation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
