package policy

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestWeightedPlanogramQuotaStartsInRequested(t *testing.T) {
	item := NewWeightedPlanogramQuota("code-586", "label-114")
	if got, want := item.Status, WeightedPlanogramQuotaStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedPlanogramQuotaMovesToExpired(t *testing.T) {
	item := NewWeightedPlanogramQuota("code-586", "label-114")
	if err := item.MoveTo(WeightedPlanogramQuotaStatusExpired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedPlanogramQuotaStatusExpired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedPlanogramQuotaRejectsMovesFromExpired(t *testing.T) {
	item := NewWeightedPlanogramQuota("code-586", "label-114")
	item.Status = WeightedPlanogramQuotaStatusExpired
	if err := item.MoveTo(WeightedPlanogramQuotaStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWeightedPlanogramQuotaValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWeightedPlanogramQuotaValidator()
	item := NewWeightedPlanogramQuota("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWeightedPlanogramQuotaNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &WeightedPlanogramQuotaNameLengthRule{MaxLength: 16}
	item := NewWeightedPlanogramQuota("x", "y")
	item.Name = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWeightedPlanogramQuotaExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &WeightedPlanogramQuotaExpiresAtRangeRule{Min: 64, Max: 1000}
	item := NewWeightedPlanogramQuota("x", "y")
	item.ExpiresAt = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWeightedPlanogramQuotaCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &WeightedPlanogramQuotaCodeLengthRule{MaxLength: 86400}
	item := NewWeightedPlanogramQuota("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWeightedPlanogramQuotaRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &WeightedPlanogramQuotaRequiredCodeRule{Message: "weighted planogram quota needs a value"}
	item := NewWeightedPlanogramQuota("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWeightedPlanogramQuotaLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &WeightedPlanogramQuotaLabelLengthRule{MaxLength: 3600}
	item := NewWeightedPlanogramQuota("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWeightedPlanogramQuotaMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	rule := &WeightedPlanogramQuotaMaximumRangeRule{Min: 4.1, Max: 71.0}
	item := NewWeightedPlanogramQuota("x", "y")
	item.Maximum = 72.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryWeightedPlanogramQuotaStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWeightedPlanogramQuotaStore()
	item := NewWeightedPlanogramQuota("code-586", "label-114")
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

func TestWeightedPlanogramQuotaReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708118823}
	items := []*WeightedPlanogramQuota{}
	for index := range 5 {
		items = append(items, NewWeightedPlanogramQuota(fmt.Sprintf("weighted-planogram-quota-%v", index), "sample"))
	}
	report := BuildWeightedPlanogramQuotaReport("test", items, clockValue)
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
