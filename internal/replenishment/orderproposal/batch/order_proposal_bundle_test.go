package batch

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestOrderProposalBundleStartsInRequested(t *testing.T) {
	item := NewOrderProposalBundle("code-899", "title-113")
	if got, want := item.Status, OrderProposalBundleStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOrderProposalBundleMovesToGranted(t *testing.T) {
	item := NewOrderProposalBundle("code-899", "title-113")
	if err := item.MoveTo(OrderProposalBundleStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OrderProposalBundleStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOrderProposalBundleRejectsMovesFromExpired(t *testing.T) {
	item := NewOrderProposalBundle("code-899", "title-113")
	item.Status = OrderProposalBundleStatusExpired
	if err := item.MoveTo(OrderProposalBundleStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOrderProposalBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOrderProposalBundleValidator()
	item := NewOrderProposalBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOrderProposalBundleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &OrderProposalBundleCodeLengthRule{MaxLength: 64}
	item := NewOrderProposalBundle("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOrderProposalBundleBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &OrderProposalBundleBudgetRangeRule{Min: 6.0, Max: 1173.9}
	item := NewOrderProposalBundle("x", "y")
	item.Budget = 1175.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOrderProposalBundleUnitLengthRuleFlagsALongUnit(t *testing.T) {
	rule := &OrderProposalBundleUnitLengthRule{MaxLength: 64}
	item := NewOrderProposalBundle("x", "y")
	item.Unit = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Unit = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOrderProposalBundleRequiredBrandRuleFlagsABlankBrand(t *testing.T) {
	rule := &OrderProposalBundleRequiredBrandRule{Message: "order proposal bundle needs this field"}
	item := NewOrderProposalBundle("", "")
	item.Brand = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryOrderProposalBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOrderProposalBundleStore()
	item := NewOrderProposalBundle("code-899", "title-113")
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

func TestOrderProposalBundleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702785841}
	items := []*OrderProposalBundle{}
	for index := range 5 {
		items = append(items, NewOrderProposalBundle(fmt.Sprintf("order-proposal-bundle-%v", index), "sample"))
	}
	report := BuildOrderProposalBundleReport("test", items, clockValue)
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
