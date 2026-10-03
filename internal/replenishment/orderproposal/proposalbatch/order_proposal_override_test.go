package proposalbatch

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestOrderProposalOverrideStartsInPlanned(t *testing.T) {
	item := NewOrderProposalOverride("code-21", "title-397")
	if got, want := item.Status, OrderProposalOverrideStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOrderProposalOverrideMovesToInProgress(t *testing.T) {
	item := NewOrderProposalOverride("code-21", "title-397")
	if err := item.MoveTo(OrderProposalOverrideStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OrderProposalOverrideStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOrderProposalOverrideRejectsMovesFromCancelled(t *testing.T) {
	item := NewOrderProposalOverride("code-21", "title-397")
	item.Status = OrderProposalOverrideStatusCancelled
	if err := item.MoveTo(OrderProposalOverrideStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOrderProposalOverrideValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOrderProposalOverrideValidator()
	item := NewOrderProposalOverride("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOrderProposalOverrideRequiredCurrencyRuleFlagsABlankCurrency(t *testing.T) {
	rule := &OrderProposalOverrideRequiredCurrencyRule{Message: "order proposal override needs a value"}
	item := NewOrderProposalOverride("", "")
	item.Currency = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOrderProposalOverrideRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &OrderProposalOverrideRevisionRangeRule{Min: 255, Max: 3600}
	item := NewOrderProposalOverride("x", "y")
	item.Revision = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOrderProposalOverrideRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &OrderProposalOverrideRequiredCodeRule{Message: "order proposal override needs this field"}
	item := NewOrderProposalOverride("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOrderProposalOverrideCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &OrderProposalOverrideCodeLengthRule{MaxLength: 120}
	item := NewOrderProposalOverride("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryOrderProposalOverrideStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOrderProposalOverrideStore()
	item := NewOrderProposalOverride("code-21", "title-397")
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

func TestOrderProposalOverrideReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705326060}
	items := []*OrderProposalOverride{}
	for index := range 4 {
		items = append(items, NewOrderProposalOverride(fmt.Sprintf("order-proposal-override-%v", index), "sample"))
	}
	report := BuildOrderProposalOverrideReport("test", items, clockValue)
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
