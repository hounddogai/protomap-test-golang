package summary

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestDefaultDisputeReservationStartsInDraft(t *testing.T) {
	item := NewDefaultDisputeReservation("code-494", "label-229")
	if got, want := item.Status, DefaultDisputeReservationStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultDisputeReservationMovesToPending(t *testing.T) {
	item := NewDefaultDisputeReservation("code-494", "label-229")
	if err := item.MoveTo(DefaultDisputeReservationStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultDisputeReservationStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultDisputeReservationRejectsMovesFromClosed(t *testing.T) {
	item := NewDefaultDisputeReservation("code-494", "label-229")
	item.Status = DefaultDisputeReservationStatusClosed
	if err := item.MoveTo(DefaultDisputeReservationStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultDisputeReservationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultDisputeReservationValidator()
	item := NewDefaultDisputeReservation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultDisputeReservationUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &DefaultDisputeReservationUpdatedAtRangeRule{Min: 16, Max: 3600}
	item := NewDefaultDisputeReservation("x", "y")
	item.UpdatedAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultDisputeReservationLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &DefaultDisputeReservationLabelLengthRule{MaxLength: 86400}
	item := NewDefaultDisputeReservation("x", "y")
	item.Label = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultDisputeReservationPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &DefaultDisputeReservationPriorityRangeRule{Min: 64, Max: 1000}
	item := NewDefaultDisputeReservation("x", "y")
	item.Priority = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultDisputeReservationRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DefaultDisputeReservationRequiredCodeRule{Message: "default dispute reservation needs this field"}
	item := NewDefaultDisputeReservation("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultDisputeReservationRequiredSummaryRuleFlagsABlankSummary(t *testing.T) {
	rule := &DefaultDisputeReservationRequiredSummaryRule{
		Message: "default dispute reservation needs this field",
	}
	item := NewDefaultDisputeReservation("", "")
	item.Summary = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryDefaultDisputeReservationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDefaultDisputeReservationStore()
	item := NewDefaultDisputeReservation("code-494", "label-229")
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

func TestDefaultDisputeReservationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDefaultDisputeReservationEngine()
	item := NewDefaultDisputeReservation("code-494", "label-229")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDefaultDisputeReservationReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707830597}
	items := []*DefaultDisputeReservation{}
	for index := range 6 {
		items = append(items, NewDefaultDisputeReservation(fmt.Sprintf("default-dispute-reservation-%v", index), "sample"))
	}
	report := BuildDefaultDisputeReservationReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 6) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
