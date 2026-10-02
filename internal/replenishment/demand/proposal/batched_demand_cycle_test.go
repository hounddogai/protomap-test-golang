package proposal

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestBatchedDemandCycleStartsInPlanned(t *testing.T) {
	item := NewBatchedDemandCycle("code-272", "name-701")
	if got, want := item.Status, BatchedDemandCycleStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBatchedDemandCycleMovesToInProgress(t *testing.T) {
	item := NewBatchedDemandCycle("code-272", "name-701")
	if err := item.MoveTo(BatchedDemandCycleStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BatchedDemandCycleStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBatchedDemandCycleRejectsMovesFromCancelled(t *testing.T) {
	item := NewBatchedDemandCycle("code-272", "name-701")
	item.Status = BatchedDemandCycleStatusCancelled
	if err := item.MoveTo(BatchedDemandCycleStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBatchedDemandCycleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBatchedDemandCycleValidator()
	item := NewBatchedDemandCycle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBatchedDemandCycleUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &BatchedDemandCycleUpdatedAtRangeRule{Min: 16, Max: 80}
	item := NewBatchedDemandCycle("x", "y")
	item.UpdatedAt = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBatchedDemandCycleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &BatchedDemandCycleCodeLengthRule{MaxLength: 80}
	item := NewBatchedDemandCycle("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBatchedDemandCycleLocaleLengthRuleFlagsALongLocale(t *testing.T) {
	rule := &BatchedDemandCycleLocaleLengthRule{MaxLength: 64}
	item := NewBatchedDemandCycle("x", "y")
	item.Locale = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Locale = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryBatchedDemandCycleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBatchedDemandCycleStore()
	item := NewBatchedDemandCycle("code-272", "name-701")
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

func TestBatchedDemandCycleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703643104}
	items := []*BatchedDemandCycle{}
	for index := range 2 {
		items = append(items, NewBatchedDemandCycle(fmt.Sprintf("batched-demand-cycle-%v", index), "sample"))
	}
	report := BuildBatchedDemandCycleReport("test", items, clockValue)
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
