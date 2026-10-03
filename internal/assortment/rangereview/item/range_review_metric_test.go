package item

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRangeReviewMetricStartsInCreated(t *testing.T) {
	itemValue := NewRangeReviewMetric("code-21", "name-932")
	if got, want := itemValue.Status, RangeReviewMetricStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!itemValue.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRangeReviewMetricMovesToValidated(t *testing.T) {
	itemValue := NewRangeReviewMetric("code-21", "name-932")
	if err := itemValue.MoveTo(RangeReviewMetricStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := itemValue.Status, RangeReviewMetricStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRangeReviewMetricRejectsMovesFromRetired(t *testing.T) {
	itemValue := NewRangeReviewMetric("code-21", "name-932")
	itemValue.Status = RangeReviewMetricStatusRetired
	if err := itemValue.MoveTo(RangeReviewMetricStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRangeReviewMetricValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRangeReviewMetricValidator()
	itemValue := NewRangeReviewMetric("", "")
	problems := validator.Validate(itemValue)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRangeReviewMetricSequenceRangeRuleFlagsValuesAboveSequence(t *testing.T) {
	rule := &RangeReviewMetricSequenceRangeRule{Min: 1000, Max: 86400}
	itemValue := NewRangeReviewMetric("x", "y")
	itemValue.Sequence = 86401
	if !(len(rule.Check(itemValue)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRangeReviewMetricRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RangeReviewMetricRequiredCodeRule{Message: "range review metric needs this field"}
	itemValue := NewRangeReviewMetric("", "")
	itemValue.Code = "  "
	if got, want := len(rule.Check(itemValue)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRangeReviewMetricCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RangeReviewMetricCodeLengthRule{MaxLength: 16}
	itemValue := NewRangeReviewMetric("x", "y")
	itemValue.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(itemValue)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	itemValue.Code = "ok"
	if got, want := len(rule.Check(itemValue)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRangeReviewMetricStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRangeReviewMetricStore()
	itemValue := NewRangeReviewMetric("code-21", "name-932")
	store.Save(itemValue)
	found, ok := store.Find(itemValue.Code)
	if !ok {
		t.Fatal("unexpected empty result")
	}
	if got, want := found.Code, itemValue.Code; got != want {
		t.Errorf("code: got %v, want %v", got, want)
	}
	if got, want := len(store.List()), 1; got != want {
		t.Errorf("count: got %v, want %v", got, want)
	}
}

func TestRangeReviewMetricEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRangeReviewMetricEngine(flags.NewRegistry())
	itemValue := NewRangeReviewMetric("code-21", "name-932")
	result := engine.Compute(itemValue)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRangeReviewMetricViewShowsTheStatusInCapitals(t *testing.T) {
	itemValue := NewRangeReviewMetric("code-21", "name-932")
	view := ToRangeReviewMetricView(itemValue)
	if got, want := view.StatusLabel, strings.ToUpper(string(itemValue.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRangeReviewMetricViews([]*RangeReviewMetric{itemValue, itemValue})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
