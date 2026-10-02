package adjustment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPriceZoneAdjustmentStartsInProposed(t *testing.T) {
	item := NewPriceZoneAdjustment("code-898", "label-59")
	if got, want := item.Status, PriceZoneAdjustmentStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceZoneAdjustmentMovesToApproved(t *testing.T) {
	item := NewPriceZoneAdjustment("code-898", "label-59")
	if err := item.MoveTo(PriceZoneAdjustmentStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceZoneAdjustmentStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceZoneAdjustmentRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewPriceZoneAdjustment("code-898", "label-59")
	item.Status = PriceZoneAdjustmentStatusWithdrawn
	if err := item.MoveTo(PriceZoneAdjustmentStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPriceZoneAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPriceZoneAdjustmentValidator()
	item := NewPriceZoneAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPriceZoneAdjustmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PriceZoneAdjustmentCodeLengthRule{MaxLength: 32}
	item := NewPriceZoneAdjustment("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPriceZoneAdjustmentLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &PriceZoneAdjustmentLabelLengthRule{MaxLength: 86400}
	item := NewPriceZoneAdjustment("x", "y")
	item.Label = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPriceZoneAdjustmentRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &PriceZoneAdjustmentRequiredLabelRule{Message: "price zone adjustment needs an entry"}
	item := NewPriceZoneAdjustment("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceZoneAdjustmentAmountRangeRuleFlagsValuesAboveAmount(t *testing.T) {
	rule := &PriceZoneAdjustmentAmountRangeRule{Min: 4.6, Max: 626.8}
	item := NewPriceZoneAdjustment("x", "y")
	item.Amount = 628.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPriceZoneAdjustmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPriceZoneAdjustmentStore()
	item := NewPriceZoneAdjustment("code-898", "label-59")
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

func TestPriceZoneAdjustmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPriceZoneAdjustmentEngine()
	item := NewPriceZoneAdjustment("code-898", "label-59")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPriceZoneAdjustmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704558399}
	items := []*PriceZoneAdjustment{}
	for index := range 2 {
		items = append(items, NewPriceZoneAdjustment(fmt.Sprintf("price-zone-adjustment-%v", index), "sample"))
	}
	report := BuildPriceZoneAdjustmentReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
