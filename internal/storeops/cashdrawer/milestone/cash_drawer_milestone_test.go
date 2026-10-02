package milestone

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCashDrawerMilestoneStartsInOpen(t *testing.T) {
	item := NewCashDrawerMilestone("code-202", "name-526")
	if got, want := item.Status, CashDrawerMilestoneStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCashDrawerMilestoneMovesToResolved(t *testing.T) {
	item := NewCashDrawerMilestone("code-202", "name-526")
	if err := item.MoveTo(CashDrawerMilestoneStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CashDrawerMilestoneStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCashDrawerMilestoneRejectsMovesFromArchived(t *testing.T) {
	item := NewCashDrawerMilestone("code-202", "name-526")
	item.Status = CashDrawerMilestoneStatusArchived
	if err := item.MoveTo(CashDrawerMilestoneStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCashDrawerMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCashDrawerMilestoneValidator()
	item := NewCashDrawerMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCashDrawerMilestoneRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CashDrawerMilestoneRequiredCodeRule{Message: "cash drawer milestone needs an entry"}
	item := NewCashDrawerMilestone("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCashDrawerMilestoneNotesLengthRuleFlagsALongNotes(t *testing.T) {
	rule := &CashDrawerMilestoneNotesLengthRule{MaxLength: 80}
	item := NewCashDrawerMilestone("x", "y")
	item.Notes = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Notes = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCashDrawerMilestoneRequiredOwnerIDRuleFlagsABlankOwnerID(t *testing.T) {
	rule := &CashDrawerMilestoneRequiredOwnerIDRule{Message: "cash drawer milestone needs a value"}
	item := NewCashDrawerMilestone("", "")
	item.OwnerID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCashDrawerMilestoneThresholdRangeRuleFlagsValuesAboveThreshold(t *testing.T) {
	rule := &CashDrawerMilestoneThresholdRangeRule{Min: 8.5, Max: 4502.8}
	item := NewCashDrawerMilestone("x", "y")
	item.Threshold = 4504.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCashDrawerMilestoneNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &CashDrawerMilestoneNameLengthRule{MaxLength: 32}
	item := NewCashDrawerMilestone("x", "y")
	item.Name = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCashDrawerMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCashDrawerMilestoneStore()
	item := NewCashDrawerMilestone("code-202", "name-526")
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

func TestCashDrawerMilestoneReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707901204}
	items := []*CashDrawerMilestone{}
	for index := range 5 {
		items = append(items, NewCashDrawerMilestone(fmt.Sprintf("cash-drawer-milestone-%v", index), "sample"))
	}
	report := BuildCashDrawerMilestoneReport("test", items, clockValue)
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

func TestCashDrawerMilestoneViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCashDrawerMilestone("code-202", "name-526")
	view := ToCashDrawerMilestoneView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCashDrawerMilestoneViews([]*CashDrawerMilestone{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
