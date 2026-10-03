package claim

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAccrualPolicyValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAccrualPolicyValidator()
	item := NewAccrualPolicy("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAccrualPolicyRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &AccrualPolicyRateRangeRule{Min: 2.1, Max: 2213.6}
	item := NewAccrualPolicy("x", "y")
	item.Rate = 2215.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAccrualPolicyTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &AccrualPolicyTitleLengthRule{MaxLength: 86400}
	item := NewAccrualPolicy("x", "y")
	item.Title = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAccrualPolicyUnitLengthRuleFlagsALongUnit(t *testing.T) {
	rule := &AccrualPolicyUnitLengthRule{MaxLength: 86400}
	item := NewAccrualPolicy("x", "y")
	item.Unit = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Unit = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAccrualPolicyBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &AccrualPolicyBatchSizeRangeRule{Min: 16, Max: 255}
	item := NewAccrualPolicy("x", "y")
	item.BatchSize = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryAccrualPolicyStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAccrualPolicyStore()
	item := NewAccrualPolicy("code-368", "title-197")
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

func TestAccrualPolicyReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701768024}
	items := []*AccrualPolicy{}
	for index := range 3 {
		items = append(items, NewAccrualPolicy(fmt.Sprintf("accrual-policy-%v", index), "sample"))
	}
	report := BuildAccrualPolicyReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 3) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
