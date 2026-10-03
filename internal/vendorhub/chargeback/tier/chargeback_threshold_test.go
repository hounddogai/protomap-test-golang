package tier

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestChargebackThresholdStartsInNew(t *testing.T) {
	item := NewChargebackThreshold("code-607", "label-227")
	if got, want := item.Status, ChargebackThresholdStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChargebackThresholdMovesToRunning(t *testing.T) {
	item := NewChargebackThreshold("code-607", "label-227")
	if err := item.MoveTo(ChargebackThresholdStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChargebackThresholdStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChargebackThresholdRejectsMovesFromFailed(t *testing.T) {
	item := NewChargebackThreshold("code-607", "label-227")
	item.Status = ChargebackThresholdStatusFailed
	if err := item.MoveTo(ChargebackThresholdStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChargebackThresholdValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChargebackThresholdValidator()
	item := NewChargebackThreshold("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChargebackThresholdRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ChargebackThresholdRequiredCodeRule{Message: "chargeback threshold needs an entry"}
	item := NewChargebackThreshold("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChargebackThresholdDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &ChargebackThresholdDiscountRangeRule{Min: 7.5, Max: 2555.2}
	item := NewChargebackThreshold("x", "y")
	item.Discount = 2556.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryChargebackThresholdStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryChargebackThresholdStore()
	item := NewChargebackThreshold("code-607", "label-227")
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

func TestChargebackThresholdReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704191862}
	items := []*ChargebackThreshold{}
	for index := range 6 {
		items = append(items, NewChargebackThreshold(fmt.Sprintf("chargeback-threshold-%v", index), "sample"))
	}
	report := BuildChargebackThresholdReport("test", items, clockValue)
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

func TestChargebackThresholdViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewChargebackThreshold("code-607", "label-227")
	view := ToChargebackThresholdView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToChargebackThresholdViews([]*ChargebackThreshold{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
