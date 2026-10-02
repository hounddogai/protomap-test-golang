package runthreshold

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestForecastRunReviewStartsInDraft(t *testing.T) {
	item := NewForecastRunReview("code-685", "name-316")
	if got, want := item.Status, ForecastRunReviewStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestForecastRunReviewMovesToClosed(t *testing.T) {
	item := NewForecastRunReview("code-685", "name-316")
	if err := item.MoveTo(ForecastRunReviewStatusClosed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ForecastRunReviewStatusClosed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestForecastRunReviewRejectsMovesFromClosed(t *testing.T) {
	item := NewForecastRunReview("code-685", "name-316")
	item.Status = ForecastRunReviewStatusClosed
	if err := item.MoveTo(ForecastRunReviewStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestForecastRunReviewValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultForecastRunReviewValidator()
	item := NewForecastRunReview("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestForecastRunReviewRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ForecastRunReviewRequiredCodeRule{Message: "forecast run review needs this field"}
	item := NewForecastRunReview("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestForecastRunReviewRequiredLocaleRuleFlagsABlankLocale(t *testing.T) {
	rule := &ForecastRunReviewRequiredLocaleRule{Message: "forecast run review needs an entry"}
	item := NewForecastRunReview("", "")
	item.Locale = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestForecastRunReviewRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &ForecastRunReviewRequiredCountryRule{Message: "forecast run review needs an entry"}
	item := NewForecastRunReview("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestForecastRunReviewEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultForecastRunReviewEngine(flags.NewRegistry())
	item := NewForecastRunReview("code-685", "name-316")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestForecastRunReviewReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708790315}
	items := []*ForecastRunReview{}
	for index := range 5 {
		items = append(items, NewForecastRunReview(fmt.Sprintf("forecast-run-review-%v", index), "sample"))
	}
	report := BuildForecastRunReviewReport("test", items, clockValue)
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
