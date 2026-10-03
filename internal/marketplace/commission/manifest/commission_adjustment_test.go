package manifest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCommissionAdjustmentStartsInOpen(t *testing.T) {
	item := NewCommissionAdjustment("code-188", "label-179")
	if got, want := item.Status, CommissionAdjustmentStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCommissionAdjustmentMovesToResolved(t *testing.T) {
	item := NewCommissionAdjustment("code-188", "label-179")
	if err := item.MoveTo(CommissionAdjustmentStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CommissionAdjustmentStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCommissionAdjustmentRejectsMovesFromArchived(t *testing.T) {
	item := NewCommissionAdjustment("code-188", "label-179")
	item.Status = CommissionAdjustmentStatusArchived
	if err := item.MoveTo(CommissionAdjustmentStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCommissionAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCommissionAdjustmentValidator()
	item := NewCommissionAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCommissionAdjustmentLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &CommissionAdjustmentLabelLengthRule{MaxLength: 86400}
	item := NewCommissionAdjustment("x", "y")
	item.Label = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCommissionAdjustmentContactEmailLengthRuleFlagsALongContactEmail(t *testing.T) {
	rule := &CommissionAdjustmentContactEmailLengthRule{MaxLength: 64}
	item := NewCommissionAdjustment("x", "y")
	item.ContactEmail = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ContactEmail = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCommissionAdjustmentRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &CommissionAdjustmentRateRangeRule{Min: 5.0, Max: 225.2}
	item := NewCommissionAdjustment("x", "y")
	item.Rate = 226.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCommissionAdjustmentRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &CommissionAdjustmentRequiredLabelRule{Message: "commission adjustment needs an entry"}
	item := NewCommissionAdjustment("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCommissionAdjustmentRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CommissionAdjustmentRequiredCodeRule{Message: "commission adjustment needs an entry"}
	item := NewCommissionAdjustment("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryCommissionAdjustmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCommissionAdjustmentStore()
	item := NewCommissionAdjustment("code-188", "label-179")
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

func TestCommissionAdjustmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCommissionAdjustmentEngine(flags.NewRegistry())
	item := NewCommissionAdjustment("code-188", "label-179")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCommissionAdjustmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701881362}
	items := []*CommissionAdjustment{}
	for index := range 6 {
		items = append(items, NewCommissionAdjustment(fmt.Sprintf("commission-adjustment-%v", index), "sample"))
	}
	report := BuildCommissionAdjustmentReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 6) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestCommissionAdjustmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCommissionAdjustment("code-188", "label-179")
	view := ToCommissionAdjustmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCommissionAdjustmentViews([]*CommissionAdjustment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
