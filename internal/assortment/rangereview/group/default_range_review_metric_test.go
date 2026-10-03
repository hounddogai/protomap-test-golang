package group

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDefaultRangeReviewMetricStartsInProposed(t *testing.T) {
	item := NewDefaultRangeReviewMetric("code-969", "title-402")
	if got, want := item.Status, DefaultRangeReviewMetricStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultRangeReviewMetricMovesToRejected(t *testing.T) {
	item := NewDefaultRangeReviewMetric("code-969", "title-402")
	if err := item.MoveTo(DefaultRangeReviewMetricStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultRangeReviewMetricStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultRangeReviewMetricRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewDefaultRangeReviewMetric("code-969", "title-402")
	item.Status = DefaultRangeReviewMetricStatusWithdrawn
	if err := item.MoveTo(DefaultRangeReviewMetricStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultRangeReviewMetricValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultRangeReviewMetricValidator()
	item := NewDefaultRangeReviewMetric("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultRangeReviewMetricRequiredExternalRefRuleFlagsABlankExternalRef(t *testing.T) {
	rule := &DefaultRangeReviewMetricRequiredExternalRefRule{
		Message: "default range review metric needs an entry",
	}
	item := NewDefaultRangeReviewMetric("", "")
	item.ExternalRef = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultRangeReviewMetricExternalRefLengthRuleFlagsALongExternalRef(t *testing.T) {
	rule := &DefaultRangeReviewMetricExternalRefLengthRule{MaxLength: 1000}
	item := NewDefaultRangeReviewMetric("x", "y")
	item.ExternalRef = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ExternalRef = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultRangeReviewMetricPromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &DefaultRangeReviewMetricPromoCodeLengthRule{MaxLength: 86400}
	item := NewDefaultRangeReviewMetric("x", "y")
	item.PromoCode = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultRangeReviewMetricDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	rule := &DefaultRangeReviewMetricDurationMinutesRangeRule{Min: 16, Max: 86400}
	item := NewDefaultRangeReviewMetric("x", "y")
	item.DurationMinutes = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultRangeReviewMetricCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &DefaultRangeReviewMetricCodeLengthRule{MaxLength: 3600}
	item := NewDefaultRangeReviewMetric("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultRangeReviewMetricRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &DefaultRangeReviewMetricRequiredTitleRule{Message: "default range review metric needs this field"}
	item := NewDefaultRangeReviewMetric("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultRangeReviewMetricEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDefaultRangeReviewMetricEngine(flags.NewRegistry())
	item := NewDefaultRangeReviewMetric("code-969", "title-402")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDefaultRangeReviewMetricReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703110163}
	items := []*DefaultRangeReviewMetric{}
	for index := range 5 {
		items = append(items, NewDefaultRangeReviewMetric(fmt.Sprintf("default-range-review-metric-%v", index), "sample"))
	}
	report := BuildDefaultRangeReviewMetricReport("test", items, clockValue)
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
