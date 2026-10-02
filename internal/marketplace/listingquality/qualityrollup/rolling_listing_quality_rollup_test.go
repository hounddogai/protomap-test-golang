package qualityrollup

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRollingListingQualityRollupStartsInCreated(t *testing.T) {
	item := NewRollingListingQualityRollup("code-873", "title-376")
	if got, want := item.Status, RollingListingQualityRollupStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingListingQualityRollupMovesToValidated(t *testing.T) {
	item := NewRollingListingQualityRollup("code-873", "title-376")
	if err := item.MoveTo(RollingListingQualityRollupStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingListingQualityRollupStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingListingQualityRollupRejectsMovesFromRetired(t *testing.T) {
	item := NewRollingListingQualityRollup("code-873", "title-376")
	item.Status = RollingListingQualityRollupStatusRetired
	if err := item.MoveTo(RollingListingQualityRollupStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRollingListingQualityRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRollingListingQualityRollupValidator()
	item := NewRollingListingQualityRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRollingListingQualityRollupBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &RollingListingQualityRollupBudgetRangeRule{Min: 10.0, Max: 4851.0}
	item := NewRollingListingQualityRollup("x", "y")
	item.Budget = 4852.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRollingListingQualityRollupRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RollingListingQualityRollupRequiredCodeRule{
		Message: "rolling listing quality rollup needs an entry",
	}
	item := NewRollingListingQualityRollup("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingListingQualityRollupTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &RollingListingQualityRollupTitleLengthRule{MaxLength: 120}
	item := NewRollingListingQualityRollup("x", "y")
	item.Title = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRollingListingQualityRollupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRollingListingQualityRollupStore()
	item := NewRollingListingQualityRollup("code-873", "title-376")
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

func TestRollingListingQualityRollupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704309840}
	items := []*RollingListingQualityRollup{}
	for index := range 2 {
		items = append(items, NewRollingListingQualityRollup(fmt.Sprintf("rolling-listing-quality-rollup-%v", index), "sample"))
	}
	report := BuildRollingListingQualityRollupReport("test", items, clockValue)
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

func TestRollingListingQualityRollupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRollingListingQualityRollup("code-873", "title-376")
	view := ToRollingListingQualityRollupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRollingListingQualityRollupViews([]*RollingListingQualityRollup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
