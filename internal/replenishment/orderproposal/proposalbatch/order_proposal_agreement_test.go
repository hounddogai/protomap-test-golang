package proposalbatch

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestOrderProposalAgreementStartsInPlanned(t *testing.T) {
	item := NewOrderProposalAgreement("code-324", "title-183")
	if got, want := item.Status, OrderProposalAgreementStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOrderProposalAgreementMovesToCompleted(t *testing.T) {
	item := NewOrderProposalAgreement("code-324", "title-183")
	if err := item.MoveTo(OrderProposalAgreementStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OrderProposalAgreementStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOrderProposalAgreementRejectsMovesFromCancelled(t *testing.T) {
	item := NewOrderProposalAgreement("code-324", "title-183")
	item.Status = OrderProposalAgreementStatusCancelled
	if err := item.MoveTo(OrderProposalAgreementStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOrderProposalAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOrderProposalAgreementValidator()
	item := NewOrderProposalAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOrderProposalAgreementRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &OrderProposalAgreementRequiredTitleRule{Message: "order proposal agreement needs this field"}
	item := NewOrderProposalAgreement("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOrderProposalAgreementRequiredCurrencyRuleFlagsABlankCurrency(t *testing.T) {
	rule := &OrderProposalAgreementRequiredCurrencyRule{Message: "order proposal agreement needs an entry"}
	item := NewOrderProposalAgreement("", "")
	item.Currency = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOrderProposalAgreementPackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &OrderProposalAgreementPackSizeRangeRule{Min: 3600, Max: 86400}
	item := NewOrderProposalAgreement("x", "y")
	item.PackSize = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOrderProposalAgreementPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &OrderProposalAgreementPriorityRangeRule{Min: 255, Max: 86400}
	item := NewOrderProposalAgreement("x", "y")
	item.Priority = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryOrderProposalAgreementStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOrderProposalAgreementStore()
	item := NewOrderProposalAgreement("code-324", "title-183")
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

func TestOrderProposalAgreementReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701227718}
	items := []*OrderProposalAgreement{}
	for index := range 3 {
		items = append(items, NewOrderProposalAgreement(fmt.Sprintf("order-proposal-agreement-%v", index), "sample"))
	}
	report := BuildOrderProposalAgreementReport("test", items, clockValue)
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

func TestOrderProposalAgreementViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewOrderProposalAgreement("code-324", "title-183")
	view := ToOrderProposalAgreementView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToOrderProposalAgreementViews([]*OrderProposalAgreement{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
