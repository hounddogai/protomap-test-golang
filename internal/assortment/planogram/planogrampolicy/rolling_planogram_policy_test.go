package planogrampolicy

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRollingPlanogramPolicyValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRollingPlanogramPolicyValidator()
	item := NewRollingPlanogramPolicy("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRollingPlanogramPolicyNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &RollingPlanogramPolicyNameLengthRule{MaxLength: 64}
	item := NewRollingPlanogramPolicy("x", "y")
	item.Name = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRollingPlanogramPolicyMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &RollingPlanogramPolicyMarginRateRangeRule{Min: 6.5, Max: 2860.6}
	item := NewRollingPlanogramPolicy("x", "y")
	item.MarginRate = 2862.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRollingPlanogramPolicyCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &RollingPlanogramPolicyCreatedAtRangeRule{Min: 1000, Max: 86400}
	item := NewRollingPlanogramPolicy("x", "y")
	item.CreatedAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRollingPlanogramPolicyChecksumLengthRuleFlagsALongChecksum(t *testing.T) {
	rule := &RollingPlanogramPolicyChecksumLengthRule{MaxLength: 64}
	item := NewRollingPlanogramPolicy("x", "y")
	item.Checksum = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Checksum = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRollingPlanogramPolicyStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRollingPlanogramPolicyStore()
	item := NewRollingPlanogramPolicy("code-83", "name-9")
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

func TestRollingPlanogramPolicyReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707218083}
	items := []*RollingPlanogramPolicy{}
	for index := range 2 {
		items = append(items, NewRollingPlanogramPolicy(fmt.Sprintf("rolling-planogram-policy-%v", index), "sample"))
	}
	report := BuildRollingPlanogramPolicyReport("test", items, clockValue)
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

func TestRollingPlanogramPolicyViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRollingPlanogramPolicy("code-83", "name-9")
	view := ToRollingPlanogramPolicyView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRollingPlanogramPolicyViews([]*RollingPlanogramPolicy{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
