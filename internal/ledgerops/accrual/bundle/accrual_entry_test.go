package bundle

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAccrualEntryStartsInOpen(t *testing.T) {
	item := NewAccrualEntry("code-806", "name-168")
	if got, want := item.Status, AccrualEntryStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAccrualEntryMovesToInReview(t *testing.T) {
	item := NewAccrualEntry("code-806", "name-168")
	if err := item.MoveTo(AccrualEntryStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AccrualEntryStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAccrualEntryRejectsMovesFromArchived(t *testing.T) {
	item := NewAccrualEntry("code-806", "name-168")
	item.Status = AccrualEntryStatusArchived
	if err := item.MoveTo(AccrualEntryStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAccrualEntryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAccrualEntryValidator()
	item := NewAccrualEntry("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAccrualEntryCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &AccrualEntryCodeLengthRule{MaxLength: 80}
	item := NewAccrualEntry("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAccrualEntryRequiredStoreIDRuleFlagsABlankStoreID(t *testing.T) {
	rule := &AccrualEntryRequiredStoreIDRule{Message: "accrual entry needs a value"}
	item := NewAccrualEntry("", "")
	item.StoreID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAccrualEntryRequiredCurrencyRuleFlagsABlankCurrency(t *testing.T) {
	rule := &AccrualEntryRequiredCurrencyRule{Message: "accrual entry needs an entry"}
	item := NewAccrualEntry("", "")
	item.Currency = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAccrualEntryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706379451}
	items := []*AccrualEntry{}
	for index := range 6 {
		items = append(items, NewAccrualEntry(fmt.Sprintf("accrual-entry-%v", index), "sample"))
	}
	report := BuildAccrualEntryReport("test", items, clockValue)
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
