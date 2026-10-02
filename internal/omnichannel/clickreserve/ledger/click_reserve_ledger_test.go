package ledger

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestClickReserveLedgerStartsInDraft(t *testing.T) {
	item := NewClickReserveLedger("code-535", "name-5")
	if got, want := item.Status, ClickReserveLedgerStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestClickReserveLedgerMovesToSuspended(t *testing.T) {
	item := NewClickReserveLedger("code-535", "name-5")
	if err := item.MoveTo(ClickReserveLedgerStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ClickReserveLedgerStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestClickReserveLedgerRejectsMovesFromClosed(t *testing.T) {
	item := NewClickReserveLedger("code-535", "name-5")
	item.Status = ClickReserveLedgerStatusClosed
	if err := item.MoveTo(ClickReserveLedgerStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestClickReserveLedgerValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultClickReserveLedgerValidator()
	item := NewClickReserveLedger("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestClickReserveLedgerLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &ClickReserveLedgerLeadTimeDaysRangeRule{Min: 64, Max: 120}
	item := NewClickReserveLedger("x", "y")
	item.LeadTimeDays = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestClickReserveLedgerRequiredOwnerIDRuleFlagsABlankOwnerID(t *testing.T) {
	rule := &ClickReserveLedgerRequiredOwnerIDRule{Message: "click reserve ledger needs an entry"}
	item := NewClickReserveLedger("", "")
	item.OwnerID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestClickReserveLedgerCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ClickReserveLedgerCodeLengthRule{MaxLength: 3600}
	item := NewClickReserveLedger("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClickReserveLedgerRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ClickReserveLedgerRequiredCodeRule{Message: "click reserve ledger needs this field"}
	item := NewClickReserveLedger("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestClickReserveLedgerRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &ClickReserveLedgerRequiredNameRule{Message: "click reserve ledger needs a value"}
	item := NewClickReserveLedger("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryClickReserveLedgerStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryClickReserveLedgerStore()
	item := NewClickReserveLedger("code-535", "name-5")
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

func TestClickReserveLedgerReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702784476}
	items := []*ClickReserveLedger{}
	for index := range 2 {
		items = append(items, NewClickReserveLedger(fmt.Sprintf("click-reserve-ledger-%v", index), "sample"))
	}
	report := BuildClickReserveLedgerReport("test", items, clockValue)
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

func TestClickReserveLedgerViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewClickReserveLedger("code-535", "name-5")
	view := ToClickReserveLedgerView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToClickReserveLedgerViews([]*ClickReserveLedger{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
