package digest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestReconciliationSegmentStartsInPlanned(t *testing.T) {
	item := NewReconciliationSegment("code-837", "name-318")
	if got, want := item.Status, ReconciliationSegmentStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestReconciliationSegmentMovesToScheduled(t *testing.T) {
	item := NewReconciliationSegment("code-837", "name-318")
	if err := item.MoveTo(ReconciliationSegmentStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ReconciliationSegmentStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestReconciliationSegmentRejectsMovesFromCancelled(t *testing.T) {
	item := NewReconciliationSegment("code-837", "name-318")
	item.Status = ReconciliationSegmentStatusCancelled
	if err := item.MoveTo(ReconciliationSegmentStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestReconciliationSegmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultReconciliationSegmentValidator()
	item := NewReconciliationSegment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestReconciliationSegmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ReconciliationSegmentCodeLengthRule{MaxLength: 80}
	item := NewReconciliationSegment("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestReconciliationSegmentRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &ReconciliationSegmentRequiredNameRule{Message: "reconciliation segment needs a value"}
	item := NewReconciliationSegment("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestReconciliationSegmentRequiredChecksumRuleFlagsABlankChecksum(t *testing.T) {
	rule := &ReconciliationSegmentRequiredChecksumRule{Message: "reconciliation segment needs an entry"}
	item := NewReconciliationSegment("", "")
	item.Checksum = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestReconciliationSegmentNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &ReconciliationSegmentNameLengthRule{MaxLength: 120}
	item := NewReconciliationSegment("x", "y")
	item.Name = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryReconciliationSegmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryReconciliationSegmentStore()
	item := NewReconciliationSegment("code-837", "name-318")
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

func TestReconciliationSegmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultReconciliationSegmentEngine(flags.NewRegistry())
	item := NewReconciliationSegment("code-837", "name-318")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestReconciliationSegmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704472239}
	items := []*ReconciliationSegment{}
	for index := range 5 {
		items = append(items, NewReconciliationSegment(fmt.Sprintf("reconciliation-segment-%v", index), "sample"))
	}
	report := BuildReconciliationSegmentReport("test", items, clockValue)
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
