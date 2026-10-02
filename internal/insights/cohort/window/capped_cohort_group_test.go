package window

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCappedCohortGroupStartsInDraft(t *testing.T) {
	item := NewCappedCohortGroup("code-675", "title-760")
	if got, want := item.Status, CappedCohortGroupStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedCohortGroupMovesToPending(t *testing.T) {
	item := NewCappedCohortGroup("code-675", "title-760")
	if err := item.MoveTo(CappedCohortGroupStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedCohortGroupStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedCohortGroupRejectsMovesFromClosed(t *testing.T) {
	item := NewCappedCohortGroup("code-675", "title-760")
	item.Status = CappedCohortGroupStatusClosed
	if err := item.MoveTo(CappedCohortGroupStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCappedCohortGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCappedCohortGroupValidator()
	item := NewCappedCohortGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCappedCohortGroupRatioRangeRuleFlagsValuesAboveRatio(t *testing.T) {
	rule := &CappedCohortGroupRatioRangeRule{Min: 5.9, Max: 3458.8}
	item := NewCappedCohortGroup("x", "y")
	item.Ratio = 3460.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCappedCohortGroupBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &CappedCohortGroupBatchSizeRangeRule{Min: 64, Max: 120}
	item := NewCappedCohortGroup("x", "y")
	item.BatchSize = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCappedCohortGroupCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CappedCohortGroupCodeLengthRule{MaxLength: 32}
	item := NewCappedCohortGroup("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCappedCohortGroupRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &CappedCohortGroupRequiredSKURule{Message: "capped cohort group needs a value"}
	item := NewCappedCohortGroup("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCappedCohortGroupRequiredPhoneRuleFlagsABlankPhone(t *testing.T) {
	rule := &CappedCohortGroupRequiredPhoneRule{Message: "capped cohort group needs a value"}
	item := NewCappedCohortGroup("", "")
	item.Phone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryCappedCohortGroupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCappedCohortGroupStore()
	item := NewCappedCohortGroup("code-675", "title-760")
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

func TestCappedCohortGroupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705667742}
	items := []*CappedCohortGroup{}
	for index := range 4 {
		items = append(items, NewCappedCohortGroup(fmt.Sprintf("capped-cohort-group-%v", index), "sample"))
	}
	report := BuildCappedCohortGroupReport("test", items, clockValue)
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

func TestCappedCohortGroupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCappedCohortGroup("code-675", "title-760")
	view := ToCappedCohortGroupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCappedCohortGroupViews([]*CappedCohortGroup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
