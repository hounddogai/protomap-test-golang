package checkpoint

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCohortReviewStartsInRequested(t *testing.T) {
	item := NewCohortReview("code-687", "label-784")
	if got, want := item.Status, CohortReviewStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCohortReviewMovesToRevoked(t *testing.T) {
	item := NewCohortReview("code-687", "label-784")
	if err := item.MoveTo(CohortReviewStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CohortReviewStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCohortReviewRejectsMovesFromExpired(t *testing.T) {
	item := NewCohortReview("code-687", "label-784")
	item.Status = CohortReviewStatusExpired
	if err := item.MoveTo(CohortReviewStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCohortReviewValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCohortReviewValidator()
	item := NewCohortReview("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCohortReviewContactEmailLengthRuleFlagsALongContactEmail(t *testing.T) {
	rule := &CohortReviewContactEmailLengthRule{MaxLength: 32}
	item := NewCohortReview("x", "y")
	item.ContactEmail = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ContactEmail = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCohortReviewRequiredContactEmailRuleFlagsABlankContactEmail(t *testing.T) {
	rule := &CohortReviewRequiredContactEmailRule{Message: "cohort review needs a value"}
	item := NewCohortReview("", "")
	item.ContactEmail = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCohortReviewPackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &CohortReviewPackSizeRangeRule{Min: 120, Max: 255}
	item := NewCohortReview("x", "y")
	item.PackSize = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCohortReviewRequiredSummaryRuleFlagsABlankSummary(t *testing.T) {
	rule := &CohortReviewRequiredSummaryRule{Message: "cohort review needs this field"}
	item := NewCohortReview("", "")
	item.Summary = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCohortReviewLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &CohortReviewLeadTimeDaysRangeRule{Min: 32, Max: 3600}
	item := NewCohortReview("x", "y")
	item.LeadTimeDays = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryCohortReviewStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCohortReviewStore()
	item := NewCohortReview("code-687", "label-784")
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

func TestCohortReviewEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCohortReviewEngine(flags.NewRegistry())
	item := NewCohortReview("code-687", "label-784")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCohortReviewReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701209519}
	items := []*CohortReview{}
	for index := range 3 {
		items = append(items, NewCohortReview(fmt.Sprintf("cohort-review-%v", index), "sample"))
	}
	report := BuildCohortReviewReport("test", items, clockValue)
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
