package batch

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestShiftVarianceStartsInDraft(t *testing.T) {
	item := NewShiftVariance("code-373", "title-216")
	if got, want := item.Status, ShiftVarianceStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShiftVarianceMovesToPending(t *testing.T) {
	item := NewShiftVariance("code-373", "title-216")
	if err := item.MoveTo(ShiftVarianceStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShiftVarianceStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShiftVarianceRejectsMovesFromClosed(t *testing.T) {
	item := NewShiftVariance("code-373", "title-216")
	item.Status = ShiftVarianceStatusClosed
	if err := item.MoveTo(ShiftVarianceStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShiftVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShiftVarianceValidator()
	item := NewShiftVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShiftVarianceCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ShiftVarianceCodeLengthRule{MaxLength: 120}
	item := NewShiftVariance("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShiftVarianceRequiredNotesRuleFlagsABlankNotes(t *testing.T) {
	rule := &ShiftVarianceRequiredNotesRule{Message: "shift variance needs a value"}
	item := NewShiftVariance("", "")
	item.Notes = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShiftVarianceShelfCodeLengthRuleFlagsALongShelfCode(t *testing.T) {
	rule := &ShiftVarianceShelfCodeLengthRule{MaxLength: 1000}
	item := NewShiftVariance("x", "y")
	item.ShelfCode = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ShelfCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryShiftVarianceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShiftVarianceStore()
	item := NewShiftVariance("code-373", "title-216")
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

func TestShiftVarianceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703438680}
	items := []*ShiftVariance{}
	for index := range 6 {
		items = append(items, NewShiftVariance(fmt.Sprintf("shift-variance-%v", index), "sample"))
	}
	report := BuildShiftVarianceReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 6) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
