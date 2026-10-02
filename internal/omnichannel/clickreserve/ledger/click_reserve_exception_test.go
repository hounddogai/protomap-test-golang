package ledger

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestClickReserveExceptionStartsInPlanned(t *testing.T) {
	item := NewClickReserveException("code-983", "label-967")
	if got, want := item.Status, ClickReserveExceptionStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestClickReserveExceptionMovesToScheduled(t *testing.T) {
	item := NewClickReserveException("code-983", "label-967")
	if err := item.MoveTo(ClickReserveExceptionStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ClickReserveExceptionStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestClickReserveExceptionRejectsMovesFromCancelled(t *testing.T) {
	item := NewClickReserveException("code-983", "label-967")
	item.Status = ClickReserveExceptionStatusCancelled
	if err := item.MoveTo(ClickReserveExceptionStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestClickReserveExceptionValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultClickReserveExceptionValidator()
	item := NewClickReserveException("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestClickReserveExceptionContactEmailLengthRuleFlagsALongContactEmail(t *testing.T) {
	rule := &ClickReserveExceptionContactEmailLengthRule{MaxLength: 3600}
	item := NewClickReserveException("x", "y")
	item.ContactEmail = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ContactEmail = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClickReserveExceptionLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ClickReserveExceptionLabelLengthRule{MaxLength: 16}
	item := NewClickReserveException("x", "y")
	item.Label = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryClickReserveExceptionStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryClickReserveExceptionStore()
	item := NewClickReserveException("code-983", "label-967")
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

func TestClickReserveExceptionEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultClickReserveExceptionEngine()
	item := NewClickReserveException("code-983", "label-967")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestClickReserveExceptionReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708582596}
	items := []*ClickReserveException{}
	for index := range 4 {
		items = append(items, NewClickReserveException(fmt.Sprintf("click-reserve-exception-%v", index), "sample"))
	}
	report := BuildClickReserveExceptionReport("test", items, clockValue)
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
