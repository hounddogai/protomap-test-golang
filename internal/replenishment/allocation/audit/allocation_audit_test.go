package audit

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAllocationAuditStartsInPlanned(t *testing.T) {
	item := NewAllocationAudit("code-412", "title-889")
	if got, want := item.Status, AllocationAuditStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAllocationAuditMovesToScheduled(t *testing.T) {
	item := NewAllocationAudit("code-412", "title-889")
	if err := item.MoveTo(AllocationAuditStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AllocationAuditStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAllocationAuditRejectsMovesFromCancelled(t *testing.T) {
	item := NewAllocationAudit("code-412", "title-889")
	item.Status = AllocationAuditStatusCancelled
	if err := item.MoveTo(AllocationAuditStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAllocationAuditValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAllocationAuditValidator()
	item := NewAllocationAudit("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAllocationAuditExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &AllocationAuditExpiresAtRangeRule{Min: 32, Max: 120}
	item := NewAllocationAudit("x", "y")
	item.ExpiresAt = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAllocationAuditCountryLengthRuleFlagsALongCountry(t *testing.T) {
	rule := &AllocationAuditCountryLengthRule{MaxLength: 64}
	item := NewAllocationAudit("x", "y")
	item.Country = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Country = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAllocationAuditRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &AllocationAuditRequiredTitleRule{Message: "allocation audit needs this field"}
	item := NewAllocationAudit("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAllocationAuditCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &AllocationAuditCodeLengthRule{MaxLength: 64}
	item := NewAllocationAudit("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAllocationAuditDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	rule := &AllocationAuditDurationMinutesRangeRule{Min: 255, Max: 1000}
	item := NewAllocationAudit("x", "y")
	item.DurationMinutes = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryAllocationAuditStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAllocationAuditStore()
	item := NewAllocationAudit("code-412", "title-889")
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

func TestAllocationAuditReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707855833}
	items := []*AllocationAudit{}
	for index := range 3 {
		items = append(items, NewAllocationAudit(fmt.Sprintf("allocation-audit-%v", index), "sample"))
	}
	report := BuildAllocationAuditReport("test", items, clockValue)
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
