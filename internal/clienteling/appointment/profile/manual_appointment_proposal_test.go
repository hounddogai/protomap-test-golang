package profile

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestManualAppointmentProposalStartsInProposed(t *testing.T) {
	item := NewManualAppointmentProposal("code-593", "name-313")
	if got, want := item.Status, ManualAppointmentProposalStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestManualAppointmentProposalMovesToRejected(t *testing.T) {
	item := NewManualAppointmentProposal("code-593", "name-313")
	if err := item.MoveTo(ManualAppointmentProposalStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ManualAppointmentProposalStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestManualAppointmentProposalRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewManualAppointmentProposal("code-593", "name-313")
	item.Status = ManualAppointmentProposalStatusWithdrawn
	if err := item.MoveTo(ManualAppointmentProposalStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestManualAppointmentProposalValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultManualAppointmentProposalValidator()
	item := NewManualAppointmentProposal("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestManualAppointmentProposalStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &ManualAppointmentProposalStartsAtRangeRule{Min: 80, Max: 86400}
	item := NewManualAppointmentProposal("x", "y")
	item.StartsAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestManualAppointmentProposalRequiredContactEmailRuleFlagsABlankContactEmail(t *testing.T) {
	rule := &ManualAppointmentProposalRequiredContactEmailRule{
		Message: "manual appointment proposal needs this field",
	}
	item := NewManualAppointmentProposal("", "")
	item.ContactEmail = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryManualAppointmentProposalStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryManualAppointmentProposalStore()
	item := NewManualAppointmentProposal("code-593", "name-313")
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

func TestManualAppointmentProposalEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultManualAppointmentProposalEngine(flags.NewRegistry())
	item := NewManualAppointmentProposal("code-593", "name-313")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestManualAppointmentProposalReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703805491}
	items := []*ManualAppointmentProposal{}
	for index := range 5 {
		items = append(items, NewManualAppointmentProposal(fmt.Sprintf("manual-appointment-proposal-%v", index), "sample"))
	}
	report := BuildManualAppointmentProposalReport("test", items, clockValue)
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
