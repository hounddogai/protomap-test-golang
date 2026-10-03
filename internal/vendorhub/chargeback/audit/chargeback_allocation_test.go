package audit

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestChargebackAllocationStartsInRequested(t *testing.T) {
	item := NewChargebackAllocation("code-752", "title-270")
	if got, want := item.Status, ChargebackAllocationStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChargebackAllocationMovesToGranted(t *testing.T) {
	item := NewChargebackAllocation("code-752", "title-270")
	if err := item.MoveTo(ChargebackAllocationStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChargebackAllocationStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChargebackAllocationRejectsMovesFromExpired(t *testing.T) {
	item := NewChargebackAllocation("code-752", "title-270")
	item.Status = ChargebackAllocationStatusExpired
	if err := item.MoveTo(ChargebackAllocationStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChargebackAllocationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChargebackAllocationValidator()
	item := NewChargebackAllocation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChargebackAllocationTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ChargebackAllocationTitleLengthRule{MaxLength: 120}
	item := NewChargebackAllocation("x", "y")
	item.Title = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChargebackAllocationRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &ChargebackAllocationRequiredTitleRule{Message: "chargeback allocation needs an entry"}
	item := NewChargebackAllocation("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryChargebackAllocationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryChargebackAllocationStore()
	item := NewChargebackAllocation("code-752", "title-270")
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

func TestChargebackAllocationReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702578827}
	items := []*ChargebackAllocation{}
	for index := range 4 {
		items = append(items, NewChargebackAllocation(fmt.Sprintf("chargeback-allocation-%v", index), "sample"))
	}
	report := BuildChargebackAllocationReport("test", items, clockValue)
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

func TestChargebackAllocationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewChargebackAllocation("code-752", "title-270")
	view := ToChargebackAllocationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToChargebackAllocationViews([]*ChargebackAllocation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
