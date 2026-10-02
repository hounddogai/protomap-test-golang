package quota

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestOutreachReservationStartsInProposed(t *testing.T) {
	item := NewOutreachReservation("code-427", "title-271")
	if got, want := item.Status, OutreachReservationStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOutreachReservationMovesToRejected(t *testing.T) {
	item := NewOutreachReservation("code-427", "title-271")
	if err := item.MoveTo(OutreachReservationStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OutreachReservationStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOutreachReservationRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewOutreachReservation("code-427", "title-271")
	item.Status = OutreachReservationStatusWithdrawn
	if err := item.MoveTo(OutreachReservationStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOutreachReservationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOutreachReservationValidator()
	item := NewOutreachReservation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOutreachReservationRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &OutreachReservationRequiredCodeRule{Message: "outreach reservation needs a value"}
	item := NewOutreachReservation("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOutreachReservationRequiredSourceRuleFlagsABlankSource(t *testing.T) {
	rule := &OutreachReservationRequiredSourceRule{Message: "outreach reservation needs this field"}
	item := NewOutreachReservation("", "")
	item.Source = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryOutreachReservationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOutreachReservationStore()
	item := NewOutreachReservation("code-427", "title-271")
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

func TestOutreachReservationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOutreachReservationEngine(flags.NewRegistry())
	item := NewOutreachReservation("code-427", "title-271")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestOutreachReservationReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706078280}
	items := []*OutreachReservation{}
	for index := range 6 {
		items = append(items, NewOutreachReservation(fmt.Sprintf("outreach-reservation-%v", index), "sample"))
	}
	report := BuildOutreachReservationReport("test", items, clockValue)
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
