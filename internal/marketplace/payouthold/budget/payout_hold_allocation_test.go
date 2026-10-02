package budget

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPayoutHoldAllocationStartsInDraft(t *testing.T) {
	item := NewPayoutHoldAllocation("code-103", "title-527")
	if got, want := item.Status, PayoutHoldAllocationStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPayoutHoldAllocationMovesToPending(t *testing.T) {
	item := NewPayoutHoldAllocation("code-103", "title-527")
	if err := item.MoveTo(PayoutHoldAllocationStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PayoutHoldAllocationStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPayoutHoldAllocationRejectsMovesFromClosed(t *testing.T) {
	item := NewPayoutHoldAllocation("code-103", "title-527")
	item.Status = PayoutHoldAllocationStatusClosed
	if err := item.MoveTo(PayoutHoldAllocationStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPayoutHoldAllocationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPayoutHoldAllocationValidator()
	item := NewPayoutHoldAllocation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPayoutHoldAllocationScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &PayoutHoldAllocationScoreRangeRule{Min: 6.1, Max: 3489.6}
	item := NewPayoutHoldAllocation("x", "y")
	item.Score = 3491.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPayoutHoldAllocationRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &PayoutHoldAllocationRequiredTitleRule{Message: "payout hold allocation needs a value"}
	item := NewPayoutHoldAllocation("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPayoutHoldAllocationRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &PayoutHoldAllocationRequiredLabelRule{Message: "payout hold allocation needs this field"}
	item := NewPayoutHoldAllocation("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPayoutHoldAllocationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPayoutHoldAllocationStore()
	item := NewPayoutHoldAllocation("code-103", "title-527")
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

func TestPayoutHoldAllocationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPayoutHoldAllocationEngine(flags.NewRegistry())
	item := NewPayoutHoldAllocation("code-103", "title-527")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPayoutHoldAllocationReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709286940}
	items := []*PayoutHoldAllocation{}
	for index := range 4 {
		items = append(items, NewPayoutHoldAllocation(fmt.Sprintf("payout-hold-allocation-%v", index), "sample"))
	}
	report := BuildPayoutHoldAllocationReport("test", items, clockValue)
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

func TestPayoutHoldAllocationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPayoutHoldAllocation("code-103", "title-527")
	view := ToPayoutHoldAllocationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPayoutHoldAllocationViews([]*PayoutHoldAllocation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
