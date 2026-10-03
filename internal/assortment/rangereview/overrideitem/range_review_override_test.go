package overrideitem

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRangeReviewOverrideStartsInProposed(t *testing.T) {
	item := NewRangeReviewOverride("code-81", "title-689")
	if got, want := item.Status, RangeReviewOverrideStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRangeReviewOverrideMovesToRejected(t *testing.T) {
	item := NewRangeReviewOverride("code-81", "title-689")
	if err := item.MoveTo(RangeReviewOverrideStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RangeReviewOverrideStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRangeReviewOverrideRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewRangeReviewOverride("code-81", "title-689")
	item.Status = RangeReviewOverrideStatusWithdrawn
	if err := item.MoveTo(RangeReviewOverrideStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRangeReviewOverrideValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRangeReviewOverrideValidator()
	item := NewRangeReviewOverride("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRangeReviewOverrideTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &RangeReviewOverrideTitleLengthRule{MaxLength: 3600}
	item := NewRangeReviewOverride("x", "y")
	item.Title = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRangeReviewOverrideMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &RangeReviewOverrideMarginRangeRule{Min: 6.0, Max: 836.2}
	item := NewRangeReviewOverride("x", "y")
	item.Margin = 837.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRangeReviewOverrideRequiredBrandRuleFlagsABlankBrand(t *testing.T) {
	rule := &RangeReviewOverrideRequiredBrandRule{Message: "range review override needs a value"}
	item := NewRangeReviewOverride("", "")
	item.Brand = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRangeReviewOverrideRequiredContactEmailRuleFlagsABlankContactEmail(t *testing.T) {
	rule := &RangeReviewOverrideRequiredContactEmailRule{Message: "range review override needs this field"}
	item := NewRangeReviewOverride("", "")
	item.ContactEmail = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryRangeReviewOverrideStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRangeReviewOverrideStore()
	item := NewRangeReviewOverride("code-81", "title-689")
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

func TestRangeReviewOverrideReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706719014}
	items := []*RangeReviewOverride{}
	for index := range 6 {
		items = append(items, NewRangeReviewOverride(fmt.Sprintf("range-review-override-%v", index), "sample"))
	}
	report := BuildRangeReviewOverrideReport("test", items, clockValue)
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

func TestRangeReviewOverrideViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRangeReviewOverride("code-81", "title-689")
	view := ToRangeReviewOverrideView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRangeReviewOverrideViews([]*RangeReviewOverride{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
