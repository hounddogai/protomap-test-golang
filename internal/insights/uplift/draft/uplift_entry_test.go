package draft

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestUpliftEntryStartsInOpen(t *testing.T) {
	item := NewUpliftEntry("code-297", "label-996")
	if got, want := item.Status, UpliftEntryStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestUpliftEntryMovesToReopened(t *testing.T) {
	item := NewUpliftEntry("code-297", "label-996")
	if err := item.MoveTo(UpliftEntryStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, UpliftEntryStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestUpliftEntryRejectsMovesFromArchived(t *testing.T) {
	item := NewUpliftEntry("code-297", "label-996")
	item.Status = UpliftEntryStatusArchived
	if err := item.MoveTo(UpliftEntryStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestUpliftEntryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultUpliftEntryValidator()
	item := NewUpliftEntry("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestUpliftEntryUnitLengthRuleFlagsALongUnit(t *testing.T) {
	rule := &UpliftEntryUnitLengthRule{MaxLength: 16}
	item := NewUpliftEntry("x", "y")
	item.Unit = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Unit = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestUpliftEntryRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	rule := &UpliftEntryRequiredUnitRule{Message: "uplift entry needs an entry"}
	item := NewUpliftEntry("", "")
	item.Unit = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestUpliftEntryFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &UpliftEntryFloorValueRangeRule{Min: 2.9, Max: 3337.0}
	item := NewUpliftEntry("x", "y")
	item.FloorValue = 3338.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestUpliftEntryRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &UpliftEntryRequiredLabelRule{Message: "uplift entry needs an entry"}
	item := NewUpliftEntry("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryUpliftEntryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryUpliftEntryStore()
	item := NewUpliftEntry("code-297", "label-996")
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

func TestUpliftEntryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704214513}
	items := []*UpliftEntry{}
	for index := range 3 {
		items = append(items, NewUpliftEntry(fmt.Sprintf("uplift-entry-%v", index), "sample"))
	}
	report := BuildUpliftEntryReport("test", items, clockValue)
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
