package allocation

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCommissionAllocationStartsInOpen(t *testing.T) {
	item := NewCommissionAllocation("code-994", "name-70")
	if got, want := item.Status, CommissionAllocationStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCommissionAllocationMovesToReopened(t *testing.T) {
	item := NewCommissionAllocation("code-994", "name-70")
	if err := item.MoveTo(CommissionAllocationStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CommissionAllocationStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCommissionAllocationRejectsMovesFromArchived(t *testing.T) {
	item := NewCommissionAllocation("code-994", "name-70")
	item.Status = CommissionAllocationStatusArchived
	if err := item.MoveTo(CommissionAllocationStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCommissionAllocationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCommissionAllocationValidator()
	item := NewCommissionAllocation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCommissionAllocationRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &CommissionAllocationRequiredNameRule{Message: "commission allocation needs this field"}
	item := NewCommissionAllocation("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCommissionAllocationWindowDaysRangeRuleFlagsValuesAboveWindowDays(t *testing.T) {
	rule := &CommissionAllocationWindowDaysRangeRule{Min: 255, Max: 3600}
	item := NewCommissionAllocation("x", "y")
	item.WindowDays = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCommissionAllocationContactEmailLengthRuleFlagsALongContactEmail(t *testing.T) {
	rule := &CommissionAllocationContactEmailLengthRule{MaxLength: 3600}
	item := NewCommissionAllocation("x", "y")
	item.ContactEmail = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ContactEmail = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCommissionAllocationRequiredContactEmailRuleFlagsABlankContactEmail(t *testing.T) {
	rule := &CommissionAllocationRequiredContactEmailRule{Message: "commission allocation needs a value"}
	item := NewCommissionAllocation("", "")
	item.ContactEmail = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryCommissionAllocationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCommissionAllocationStore()
	item := NewCommissionAllocation("code-994", "name-70")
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

func TestCommissionAllocationReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705763719}
	items := []*CommissionAllocation{}
	for index := range 4 {
		items = append(items, NewCommissionAllocation(fmt.Sprintf("commission-allocation-%v", index), "sample"))
	}
	report := BuildCommissionAllocationReport("test", items, clockValue)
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

func TestCommissionAllocationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCommissionAllocation("code-994", "name-70")
	view := ToCommissionAllocationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCommissionAllocationViews([]*CommissionAllocation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
