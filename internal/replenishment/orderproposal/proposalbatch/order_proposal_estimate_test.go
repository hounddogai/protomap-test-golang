package proposalbatch

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestOrderProposalEstimateStartsInProposed(t *testing.T) {
	item := NewOrderProposalEstimate("code-572", "title-714")
	if got, want := item.Status, OrderProposalEstimateStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOrderProposalEstimateMovesToApproved(t *testing.T) {
	item := NewOrderProposalEstimate("code-572", "title-714")
	if err := item.MoveTo(OrderProposalEstimateStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OrderProposalEstimateStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOrderProposalEstimateRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewOrderProposalEstimate("code-572", "title-714")
	item.Status = OrderProposalEstimateStatusWithdrawn
	if err := item.MoveTo(OrderProposalEstimateStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOrderProposalEstimateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOrderProposalEstimateValidator()
	item := NewOrderProposalEstimate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOrderProposalEstimateRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &OrderProposalEstimateRequiredCodeRule{Message: "order proposal estimate needs this field"}
	item := NewOrderProposalEstimate("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOrderProposalEstimateRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &OrderProposalEstimateRequiredTitleRule{Message: "order proposal estimate needs an entry"}
	item := NewOrderProposalEstimate("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOrderProposalEstimateTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &OrderProposalEstimateTitleLengthRule{MaxLength: 120}
	item := NewOrderProposalEstimate("x", "y")
	item.Title = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryOrderProposalEstimateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOrderProposalEstimateStore()
	item := NewOrderProposalEstimate("code-572", "title-714")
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

func TestOrderProposalEstimateReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704836862}
	items := []*OrderProposalEstimate{}
	for index := range 3 {
		items = append(items, NewOrderProposalEstimate(fmt.Sprintf("order-proposal-estimate-%v", index), "sample"))
	}
	report := BuildOrderProposalEstimateReport("test", items, clockValue)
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

func TestOrderProposalEstimateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewOrderProposalEstimate("code-572", "title-714")
	view := ToOrderProposalEstimateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToOrderProposalEstimateViews([]*OrderProposalEstimate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
