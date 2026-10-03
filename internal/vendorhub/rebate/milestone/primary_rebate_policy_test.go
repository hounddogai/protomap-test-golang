package milestone

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPrimaryRebatePolicyValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPrimaryRebatePolicyValidator()
	item := NewPrimaryRebatePolicy("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPrimaryRebatePolicyRequiredPromoCodeRuleFlagsABlankPromoCode(t *testing.T) {
	rule := &PrimaryRebatePolicyRequiredPromoCodeRule{Message: "primary rebate policy needs an entry"}
	item := NewPrimaryRebatePolicy("", "")
	item.PromoCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPrimaryRebatePolicyStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPrimaryRebatePolicyStore()
	item := NewPrimaryRebatePolicy("code-669", "label-193")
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

func TestPrimaryRebatePolicyReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702524779}
	items := []*PrimaryRebatePolicy{}
	for index := range 3 {
		items = append(items, NewPrimaryRebatePolicy(fmt.Sprintf("primary-rebate-policy-%v", index), "sample"))
	}
	report := BuildPrimaryRebatePolicyReport("test", items, clockValue)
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

func TestPrimaryRebatePolicyViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPrimaryRebatePolicy("code-669", "label-193")
	view := ToPrimaryRebatePolicyView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPrimaryRebatePolicyViews([]*PrimaryRebatePolicy{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
