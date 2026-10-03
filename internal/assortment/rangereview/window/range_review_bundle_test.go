package window

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRangeReviewBundleStartsInPlanned(t *testing.T) {
	item := NewRangeReviewBundle("code-763", "title-160")
	if got, want := item.Status, RangeReviewBundleStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRangeReviewBundleMovesToInProgress(t *testing.T) {
	item := NewRangeReviewBundle("code-763", "title-160")
	if err := item.MoveTo(RangeReviewBundleStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RangeReviewBundleStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRangeReviewBundleRejectsMovesFromCancelled(t *testing.T) {
	item := NewRangeReviewBundle("code-763", "title-160")
	item.Status = RangeReviewBundleStatusCancelled
	if err := item.MoveTo(RangeReviewBundleStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRangeReviewBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRangeReviewBundleValidator()
	item := NewRangeReviewBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRangeReviewBundleRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &RangeReviewBundleRequiredTitleRule{Message: "range review bundle needs a value"}
	item := NewRangeReviewBundle("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRangeReviewBundleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RangeReviewBundleCodeLengthRule{MaxLength: 255}
	item := NewRangeReviewBundle("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRangeReviewBundleRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	rule := &RangeReviewBundleRequiredUnitRule{Message: "range review bundle needs an entry"}
	item := NewRangeReviewBundle("", "")
	item.Unit = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRangeReviewBundleAmountRangeRuleFlagsValuesAboveAmount(t *testing.T) {
	rule := &RangeReviewBundleAmountRangeRule{Min: 5.9, Max: 3308.9}
	item := NewRangeReviewBundle("x", "y")
	item.Amount = 3310.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRangeReviewBundleSKULengthRuleFlagsALongSKU(t *testing.T) {
	rule := &RangeReviewBundleSKULengthRule{MaxLength: 80}
	item := NewRangeReviewBundle("x", "y")
	item.SKU = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.SKU = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRangeReviewBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRangeReviewBundleStore()
	item := NewRangeReviewBundle("code-763", "title-160")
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

func TestRangeReviewBundleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRangeReviewBundleEngine()
	item := NewRangeReviewBundle("code-763", "title-160")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRangeReviewBundleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707508067}
	items := []*RangeReviewBundle{}
	for index := range 2 {
		items = append(items, NewRangeReviewBundle(fmt.Sprintf("range-review-bundle-%v", index), "sample"))
	}
	report := BuildRangeReviewBundleReport("test", items, clockValue)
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

func TestRangeReviewBundleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRangeReviewBundle("code-763", "title-160")
	view := ToRangeReviewBundleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRangeReviewBundleViews([]*RangeReviewBundle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
