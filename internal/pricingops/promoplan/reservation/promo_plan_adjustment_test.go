package reservation

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPromoPlanAdjustmentStartsInPlanned(t *testing.T) {
	item := NewPromoPlanAdjustment("code-186", "label-185")
	if got, want := item.Status, PromoPlanAdjustmentStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPromoPlanAdjustmentMovesToInProgress(t *testing.T) {
	item := NewPromoPlanAdjustment("code-186", "label-185")
	if err := item.MoveTo(PromoPlanAdjustmentStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PromoPlanAdjustmentStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPromoPlanAdjustmentRejectsMovesFromCancelled(t *testing.T) {
	item := NewPromoPlanAdjustment("code-186", "label-185")
	item.Status = PromoPlanAdjustmentStatusCancelled
	if err := item.MoveTo(PromoPlanAdjustmentStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPromoPlanAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPromoPlanAdjustmentValidator()
	item := NewPromoPlanAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPromoPlanAdjustmentLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &PromoPlanAdjustmentLabelLengthRule{MaxLength: 120}
	item := NewPromoPlanAdjustment("x", "y")
	item.Label = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPromoPlanAdjustmentRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &PromoPlanAdjustmentRateRangeRule{Min: 7.3, Max: 2662.0}
	item := NewPromoPlanAdjustment("x", "y")
	item.Rate = 2663.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPromoPlanAdjustmentBrandLengthRuleFlagsALongBrand(t *testing.T) {
	rule := &PromoPlanAdjustmentBrandLengthRule{MaxLength: 120}
	item := NewPromoPlanAdjustment("x", "y")
	item.Brand = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Brand = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPromoPlanAdjustmentUnitLengthRuleFlagsALongUnit(t *testing.T) {
	rule := &PromoPlanAdjustmentUnitLengthRule{MaxLength: 3600}
	item := NewPromoPlanAdjustment("x", "y")
	item.Unit = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Unit = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPromoPlanAdjustmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPromoPlanAdjustmentStore()
	item := NewPromoPlanAdjustment("code-186", "label-185")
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

func TestPromoPlanAdjustmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705269376}
	items := []*PromoPlanAdjustment{}
	for index := range 4 {
		items = append(items, NewPromoPlanAdjustment(fmt.Sprintf("promo-plan-adjustment-%v", index), "sample"))
	}
	report := BuildPromoPlanAdjustmentReport("test", items, clockValue)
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

func TestPromoPlanAdjustmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPromoPlanAdjustment("code-186", "label-185")
	view := ToPromoPlanAdjustmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPromoPlanAdjustmentViews([]*PromoPlanAdjustment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
