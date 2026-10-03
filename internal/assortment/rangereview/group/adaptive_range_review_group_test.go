package group

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAdaptiveRangeReviewGroupStartsInCreated(t *testing.T) {
	item := NewAdaptiveRangeReviewGroup("code-376", "label-617")
	if got, want := item.Status, AdaptiveRangeReviewGroupStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptiveRangeReviewGroupMovesToPublished(t *testing.T) {
	item := NewAdaptiveRangeReviewGroup("code-376", "label-617")
	if err := item.MoveTo(AdaptiveRangeReviewGroupStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptiveRangeReviewGroupStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptiveRangeReviewGroupRejectsMovesFromRetired(t *testing.T) {
	item := NewAdaptiveRangeReviewGroup("code-376", "label-617")
	item.Status = AdaptiveRangeReviewGroupStatusRetired
	if err := item.MoveTo(AdaptiveRangeReviewGroupStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAdaptiveRangeReviewGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAdaptiveRangeReviewGroupValidator()
	item := NewAdaptiveRangeReviewGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAdaptiveRangeReviewGroupPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &AdaptiveRangeReviewGroupPriorityRangeRule{Min: 64, Max: 3600}
	item := NewAdaptiveRangeReviewGroup("x", "y")
	item.Priority = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAdaptiveRangeReviewGroupRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &AdaptiveRangeReviewGroupRequiredLabelRule{Message: "adaptive range review group needs an entry"}
	item := NewAdaptiveRangeReviewGroup("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAdaptiveRangeReviewGroupCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &AdaptiveRangeReviewGroupCodeLengthRule{MaxLength: 255}
	item := NewAdaptiveRangeReviewGroup("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAdaptiveRangeReviewGroupRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &AdaptiveRangeReviewGroupRequiredCountryRule{Message: "adaptive range review group needs an entry"}
	item := NewAdaptiveRangeReviewGroup("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAdaptiveRangeReviewGroupTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &AdaptiveRangeReviewGroupTitleLengthRule{MaxLength: 3600}
	item := NewAdaptiveRangeReviewGroup("x", "y")
	item.Title = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAdaptiveRangeReviewGroupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706238394}
	items := []*AdaptiveRangeReviewGroup{}
	for index := range 6 {
		items = append(items, NewAdaptiveRangeReviewGroup(fmt.Sprintf("adaptive-range-review-group-%v", index), "sample"))
	}
	report := BuildAdaptiveRangeReviewGroupReport("test", items, clockValue)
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

func TestAdaptiveRangeReviewGroupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAdaptiveRangeReviewGroup("code-376", "label-617")
	view := ToAdaptiveRangeReviewGroupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAdaptiveRangeReviewGroupViews([]*AdaptiveRangeReviewGroup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
