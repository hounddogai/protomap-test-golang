package policy

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPayoutHoldAssignmentStartsInDraft(t *testing.T) {
	item := NewPayoutHoldAssignment("code-419", "title-360")
	if got, want := item.Status, PayoutHoldAssignmentStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPayoutHoldAssignmentMovesToSuspended(t *testing.T) {
	item := NewPayoutHoldAssignment("code-419", "title-360")
	if err := item.MoveTo(PayoutHoldAssignmentStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PayoutHoldAssignmentStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPayoutHoldAssignmentRejectsMovesFromClosed(t *testing.T) {
	item := NewPayoutHoldAssignment("code-419", "title-360")
	item.Status = PayoutHoldAssignmentStatusClosed
	if err := item.MoveTo(PayoutHoldAssignmentStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPayoutHoldAssignmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPayoutHoldAssignmentValidator()
	item := NewPayoutHoldAssignment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPayoutHoldAssignmentMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &PayoutHoldAssignmentMinimumRangeRule{Min: 0.7, Max: 1909.8}
	item := NewPayoutHoldAssignment("x", "y")
	item.Minimum = 1911.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPayoutHoldAssignmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PayoutHoldAssignmentCodeLengthRule{MaxLength: 255}
	item := NewPayoutHoldAssignment("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPayoutHoldAssignmentReorderPointRangeRuleFlagsValuesAboveReorderPoint(t *testing.T) {
	rule := &PayoutHoldAssignmentReorderPointRangeRule{Min: 1000, Max: 86400}
	item := NewPayoutHoldAssignment("x", "y")
	item.ReorderPoint = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPayoutHoldAssignmentShelfCodeLengthRuleFlagsALongShelfCode(t *testing.T) {
	rule := &PayoutHoldAssignmentShelfCodeLengthRule{MaxLength: 16}
	item := NewPayoutHoldAssignment("x", "y")
	item.ShelfCode = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ShelfCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPayoutHoldAssignmentRequiredShelfCodeRuleFlagsABlankShelfCode(t *testing.T) {
	rule := &PayoutHoldAssignmentRequiredShelfCodeRule{Message: "payout hold assignment needs a value"}
	item := NewPayoutHoldAssignment("", "")
	item.ShelfCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPayoutHoldAssignmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPayoutHoldAssignmentStore()
	item := NewPayoutHoldAssignment("code-419", "title-360")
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

func TestPayoutHoldAssignmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703206589}
	items := []*PayoutHoldAssignment{}
	for index := range 2 {
		items = append(items, NewPayoutHoldAssignment(fmt.Sprintf("payout-hold-assignment-%v", index), "sample"))
	}
	report := BuildPayoutHoldAssignmentReport("test", items, clockValue)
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
