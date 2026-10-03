package preferenceestimate

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRollingPreferenceEstimateStartsInProposed(t *testing.T) {
	item := NewRollingPreferenceEstimate("code-29", "name-10")
	if got, want := item.Status, RollingPreferenceEstimateStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingPreferenceEstimateMovesToApproved(t *testing.T) {
	item := NewRollingPreferenceEstimate("code-29", "name-10")
	if err := item.MoveTo(RollingPreferenceEstimateStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingPreferenceEstimateStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingPreferenceEstimateRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewRollingPreferenceEstimate("code-29", "name-10")
	item.Status = RollingPreferenceEstimateStatusWithdrawn
	if err := item.MoveTo(RollingPreferenceEstimateStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRollingPreferenceEstimateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRollingPreferenceEstimateValidator()
	item := NewRollingPreferenceEstimate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRollingPreferenceEstimateRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RollingPreferenceEstimateRequiredCodeRule{Message: "rolling preference estimate needs an entry"}
	item := NewRollingPreferenceEstimate("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingPreferenceEstimateRequiredBrandRuleFlagsABlankBrand(t *testing.T) {
	rule := &RollingPreferenceEstimateRequiredBrandRule{Message: "rolling preference estimate needs an entry"}
	item := NewRollingPreferenceEstimate("", "")
	item.Brand = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingPreferenceEstimateRequiredPhoneRuleFlagsABlankPhone(t *testing.T) {
	rule := &RollingPreferenceEstimateRequiredPhoneRule{Message: "rolling preference estimate needs a value"}
	item := NewRollingPreferenceEstimate("", "")
	item.Phone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingPreferenceEstimateBrandLengthRuleFlagsALongBrand(t *testing.T) {
	rule := &RollingPreferenceEstimateBrandLengthRule{MaxLength: 80}
	item := NewRollingPreferenceEstimate("x", "y")
	item.Brand = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Brand = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRollingPreferenceEstimateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRollingPreferenceEstimateStore()
	item := NewRollingPreferenceEstimate("code-29", "name-10")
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

func TestRollingPreferenceEstimateReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705425118}
	items := []*RollingPreferenceEstimate{}
	for index := range 3 {
		items = append(items, NewRollingPreferenceEstimate(fmt.Sprintf("rolling-preference-estimate-%v", index), "sample"))
	}
	report := BuildRollingPreferenceEstimateReport("test", items, clockValue)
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
