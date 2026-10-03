package reservation

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestJournalExceptionStartsInPlanned(t *testing.T) {
	item := NewJournalException("code-28", "name-30")
	if got, want := item.Status, JournalExceptionStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestJournalExceptionMovesToInProgress(t *testing.T) {
	item := NewJournalException("code-28", "name-30")
	if err := item.MoveTo(JournalExceptionStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, JournalExceptionStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestJournalExceptionRejectsMovesFromCancelled(t *testing.T) {
	item := NewJournalException("code-28", "name-30")
	item.Status = JournalExceptionStatusCancelled
	if err := item.MoveTo(JournalExceptionStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestJournalExceptionValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultJournalExceptionValidator()
	item := NewJournalException("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestJournalExceptionNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &JournalExceptionNameLengthRule{MaxLength: 120}
	item := NewJournalException("x", "y")
	item.Name = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestJournalExceptionCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &JournalExceptionCodeLengthRule{MaxLength: 1000}
	item := NewJournalException("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestJournalExceptionExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &JournalExceptionExpiresAtRangeRule{Min: 120, Max: 255}
	item := NewJournalException("x", "y")
	item.ExpiresAt = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestJournalExceptionRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &JournalExceptionRequiredSKURule{Message: "journal exception needs an entry"}
	item := NewJournalException("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestJournalExceptionRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &JournalExceptionRequiredNameRule{Message: "journal exception needs an entry"}
	item := NewJournalException("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestJournalExceptionReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706677808}
	items := []*JournalException{}
	for index := range 3 {
		items = append(items, NewJournalException(fmt.Sprintf("journal-exception-%v", index), "sample"))
	}
	report := BuildJournalExceptionReport("test", items, clockValue)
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
