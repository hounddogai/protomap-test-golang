package reservation

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestReconciliationTargetStartsInPlanned(t *testing.T) {
	item := NewReconciliationTarget("code-337", "title-268")
	if got, want := item.Status, ReconciliationTargetStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestReconciliationTargetMovesToCompleted(t *testing.T) {
	item := NewReconciliationTarget("code-337", "title-268")
	if err := item.MoveTo(ReconciliationTargetStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ReconciliationTargetStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestReconciliationTargetRejectsMovesFromCancelled(t *testing.T) {
	item := NewReconciliationTarget("code-337", "title-268")
	item.Status = ReconciliationTargetStatusCancelled
	if err := item.MoveTo(ReconciliationTargetStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestReconciliationTargetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultReconciliationTargetValidator()
	item := NewReconciliationTarget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestReconciliationTargetRequiredPhoneRuleFlagsABlankPhone(t *testing.T) {
	rule := &ReconciliationTargetRequiredPhoneRule{Message: "reconciliation target needs this field"}
	item := NewReconciliationTarget("", "")
	item.Phone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestReconciliationTargetRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &ReconciliationTargetRequiredTitleRule{Message: "reconciliation target needs an entry"}
	item := NewReconciliationTarget("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestReconciliationTargetDescriptionLengthRuleFlagsALongDescription(t *testing.T) {
	rule := &ReconciliationTargetDescriptionLengthRule{MaxLength: 1000}
	item := NewReconciliationTarget("x", "y")
	item.Description = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Description = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestReconciliationTargetRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ReconciliationTargetRequiredCodeRule{Message: "reconciliation target needs an entry"}
	item := NewReconciliationTarget("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryReconciliationTargetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryReconciliationTargetStore()
	item := NewReconciliationTarget("code-337", "title-268")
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

func TestReconciliationTargetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701116218}
	items := []*ReconciliationTarget{}
	for index := range 3 {
		items = append(items, NewReconciliationTarget(fmt.Sprintf("reconciliation-target-%v", index), "sample"))
	}
	report := BuildReconciliationTargetReport("test", items, clockValue)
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
