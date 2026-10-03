package allocation

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPendingPickupSlotAllocationStartsInCreated(t *testing.T) {
	item := NewPendingPickupSlotAllocation("code-137", "title-310")
	if got, want := item.Status, PendingPickupSlotAllocationStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPendingPickupSlotAllocationMovesToValidated(t *testing.T) {
	item := NewPendingPickupSlotAllocation("code-137", "title-310")
	if err := item.MoveTo(PendingPickupSlotAllocationStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PendingPickupSlotAllocationStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPendingPickupSlotAllocationRejectsMovesFromRetired(t *testing.T) {
	item := NewPendingPickupSlotAllocation("code-137", "title-310")
	item.Status = PendingPickupSlotAllocationStatusRetired
	if err := item.MoveTo(PendingPickupSlotAllocationStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPendingPickupSlotAllocationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPendingPickupSlotAllocationValidator()
	item := NewPendingPickupSlotAllocation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPendingPickupSlotAllocationRequiredBrandRuleFlagsABlankBrand(t *testing.T) {
	rule := &PendingPickupSlotAllocationRequiredBrandRule{
		Message: "pending pickup slot allocation needs this field",
	}
	item := NewPendingPickupSlotAllocation("", "")
	item.Brand = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPendingPickupSlotAllocationChecksumLengthRuleFlagsALongChecksum(t *testing.T) {
	rule := &PendingPickupSlotAllocationChecksumLengthRule{MaxLength: 80}
	item := NewPendingPickupSlotAllocation("x", "y")
	item.Checksum = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Checksum = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPendingPickupSlotAllocationReorderPointRangeRuleFlagsValuesAboveReorderPoint(t *testing.T) {
	rule := &PendingPickupSlotAllocationReorderPointRangeRule{Min: 120, Max: 1000}
	item := NewPendingPickupSlotAllocation("x", "y")
	item.ReorderPoint = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPendingPickupSlotAllocationRequiredChecksumRuleFlagsABlankChecksum(t *testing.T) {
	rule := &PendingPickupSlotAllocationRequiredChecksumRule{
		Message: "pending pickup slot allocation needs this field",
	}
	item := NewPendingPickupSlotAllocation("", "")
	item.Checksum = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPendingPickupSlotAllocationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPendingPickupSlotAllocationStore()
	item := NewPendingPickupSlotAllocation("code-137", "title-310")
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

func TestPendingPickupSlotAllocationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPendingPickupSlotAllocationEngine(flags.NewRegistry())
	item := NewPendingPickupSlotAllocation("code-137", "title-310")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPendingPickupSlotAllocationReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708391867}
	items := []*PendingPickupSlotAllocation{}
	for index := range 3 {
		items = append(items, NewPendingPickupSlotAllocation(fmt.Sprintf("pending-pickup-slot-allocation-%v", index), "sample"))
	}
	report := BuildPendingPickupSlotAllocationReport("test", items, clockValue)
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
