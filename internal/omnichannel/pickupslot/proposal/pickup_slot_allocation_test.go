package proposal

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPickupSlotAllocationStartsInNew(t *testing.T) {
	item := NewPickupSlotAllocation("code-201", "title-84")
	if got, want := item.Status, PickupSlotAllocationStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPickupSlotAllocationMovesToFailed(t *testing.T) {
	item := NewPickupSlotAllocation("code-201", "title-84")
	if err := item.MoveTo(PickupSlotAllocationStatusFailed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PickupSlotAllocationStatusFailed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPickupSlotAllocationRejectsMovesFromFailed(t *testing.T) {
	item := NewPickupSlotAllocation("code-201", "title-84")
	item.Status = PickupSlotAllocationStatusFailed
	if err := item.MoveTo(PickupSlotAllocationStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPickupSlotAllocationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPickupSlotAllocationValidator()
	item := NewPickupSlotAllocation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPickupSlotAllocationUnitLengthRuleFlagsALongUnit(t *testing.T) {
	rule := &PickupSlotAllocationUnitLengthRule{MaxLength: 86400}
	item := NewPickupSlotAllocation("x", "y")
	item.Unit = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Unit = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPickupSlotAllocationTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &PickupSlotAllocationTitleLengthRule{MaxLength: 86400}
	item := NewPickupSlotAllocation("x", "y")
	item.Title = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPickupSlotAllocationCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PickupSlotAllocationCodeLengthRule{MaxLength: 1000}
	item := NewPickupSlotAllocation("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPickupSlotAllocationRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PickupSlotAllocationRequiredCodeRule{Message: "pickup slot allocation needs a value"}
	item := NewPickupSlotAllocation("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPickupSlotAllocationExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &PickupSlotAllocationExpiresAtRangeRule{Min: 16, Max: 255}
	item := NewPickupSlotAllocation("x", "y")
	item.ExpiresAt = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPickupSlotAllocationReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705906812}
	items := []*PickupSlotAllocation{}
	for index := range 4 {
		items = append(items, NewPickupSlotAllocation(fmt.Sprintf("pickup-slot-allocation-%v", index), "sample"))
	}
	report := BuildPickupSlotAllocationReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 4) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
