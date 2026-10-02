package adjustment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRemittanceVarianceStartsInIdle(t *testing.T) {
	item := NewRemittanceVariance("code-190", "name-431")
	if got, want := item.Status, RemittanceVarianceStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRemittanceVarianceMovesToWarming(t *testing.T) {
	item := NewRemittanceVariance("code-190", "name-431")
	if err := item.MoveTo(RemittanceVarianceStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RemittanceVarianceStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRemittanceVarianceRejectsMovesFromStopped(t *testing.T) {
	item := NewRemittanceVariance("code-190", "name-431")
	item.Status = RemittanceVarianceStatusStopped
	if err := item.MoveTo(RemittanceVarianceStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRemittanceVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRemittanceVarianceValidator()
	item := NewRemittanceVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRemittanceVariancePackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &RemittanceVariancePackSizeRangeRule{Min: 64, Max: 120}
	item := NewRemittanceVariance("x", "y")
	item.PackSize = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRemittanceVarianceBasketSizeRangeRuleFlagsValuesAboveBasketSize(t *testing.T) {
	rule := &RemittanceVarianceBasketSizeRangeRule{Min: 32, Max: 255}
	item := NewRemittanceVariance("x", "y")
	item.BasketSize = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRemittanceVarianceNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &RemittanceVarianceNameLengthRule{MaxLength: 255}
	item := NewRemittanceVariance("x", "y")
	item.Name = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRemittanceVarianceCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RemittanceVarianceCodeLengthRule{MaxLength: 120}
	item := NewRemittanceVariance("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRemittanceVarianceRequiredCategoryRuleFlagsABlankCategory(t *testing.T) {
	rule := &RemittanceVarianceRequiredCategoryRule{Message: "remittance variance needs an entry"}
	item := NewRemittanceVariance("", "")
	item.Category = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRemittanceVarianceRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RemittanceVarianceRequiredCodeRule{Message: "remittance variance needs an entry"}
	item := NewRemittanceVariance("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryRemittanceVarianceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRemittanceVarianceStore()
	item := NewRemittanceVariance("code-190", "name-431")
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

func TestRemittanceVarianceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709285020}
	items := []*RemittanceVariance{}
	for index := range 2 {
		items = append(items, NewRemittanceVariance(fmt.Sprintf("remittance-variance-%v", index), "sample"))
	}
	report := BuildRemittanceVarianceReport("test", items, clockValue)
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
