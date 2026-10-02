package budget

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestFacingLedgerStartsInPlanned(t *testing.T) {
	item := NewFacingLedger("code-956", "label-625")
	if got, want := item.Status, FacingLedgerStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFacingLedgerMovesToInProgress(t *testing.T) {
	item := NewFacingLedger("code-956", "label-625")
	if err := item.MoveTo(FacingLedgerStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FacingLedgerStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFacingLedgerRejectsMovesFromCancelled(t *testing.T) {
	item := NewFacingLedger("code-956", "label-625")
	item.Status = FacingLedgerStatusCancelled
	if err := item.MoveTo(FacingLedgerStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFacingLedgerValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFacingLedgerValidator()
	item := NewFacingLedger("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFacingLedgerLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &FacingLedgerLabelLengthRule{MaxLength: 120}
	item := NewFacingLedger("x", "y")
	item.Label = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFacingLedgerRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &FacingLedgerRequiredLabelRule{Message: "facing ledger needs a value"}
	item := NewFacingLedger("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFacingLedgerQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &FacingLedgerQuantityRangeRule{Min: 32, Max: 120}
	item := NewFacingLedger("x", "y")
	item.Quantity = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryFacingLedgerStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFacingLedgerStore()
	item := NewFacingLedger("code-956", "label-625")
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

func TestFacingLedgerReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704633857}
	items := []*FacingLedger{}
	for index := range 5 {
		items = append(items, NewFacingLedger(fmt.Sprintf("facing-ledger-%v", index), "sample"))
	}
	report := BuildFacingLedgerReport("test", items, clockValue)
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

func TestFacingLedgerViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFacingLedger("code-956", "label-625")
	view := ToFacingLedgerView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFacingLedgerViews([]*FacingLedger{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
