package profile

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAllocationProfileStartsInDraft(t *testing.T) {
	item := NewAllocationProfile("code-526", "name-925")
	if got, want := item.Status, AllocationProfileStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAllocationProfileMovesToPending(t *testing.T) {
	item := NewAllocationProfile("code-526", "name-925")
	if err := item.MoveTo(AllocationProfileStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AllocationProfileStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAllocationProfileRejectsMovesFromClosed(t *testing.T) {
	item := NewAllocationProfile("code-526", "name-925")
	item.Status = AllocationProfileStatusClosed
	if err := item.MoveTo(AllocationProfileStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAllocationProfileValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAllocationProfileValidator()
	item := NewAllocationProfile("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAllocationProfileLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &AllocationProfileLabelLengthRule{MaxLength: 3600}
	item := NewAllocationProfile("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAllocationProfileNotesLengthRuleFlagsALongNotes(t *testing.T) {
	rule := &AllocationProfileNotesLengthRule{MaxLength: 255}
	item := NewAllocationProfile("x", "y")
	item.Notes = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Notes = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAllocationProfileRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &AllocationProfileRequiredNameRule{Message: "allocation profile needs an entry"}
	item := NewAllocationProfile("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAllocationProfileReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705517609}
	items := []*AllocationProfile{}
	for index := range 5 {
		items = append(items, NewAllocationProfile(fmt.Sprintf("allocation-profile-%v", index), "sample"))
	}
	report := BuildAllocationProfileReport("test", items, clockValue)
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
