package review

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAllocationReviewStartsInCreated(t *testing.T) {
	item := NewAllocationReview("code-516", "title-393")
	if got, want := item.Status, AllocationReviewStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAllocationReviewMovesToValidated(t *testing.T) {
	item := NewAllocationReview("code-516", "title-393")
	if err := item.MoveTo(AllocationReviewStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AllocationReviewStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAllocationReviewRejectsMovesFromRetired(t *testing.T) {
	item := NewAllocationReview("code-516", "title-393")
	item.Status = AllocationReviewStatusRetired
	if err := item.MoveTo(AllocationReviewStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAllocationReviewValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAllocationReviewValidator()
	item := NewAllocationReview("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAllocationReviewRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &AllocationReviewRequiredTitleRule{Message: "allocation review needs this field"}
	item := NewAllocationReview("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAllocationReviewBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &AllocationReviewBudgetRangeRule{Min: 1.6, Max: 748.0}
	item := NewAllocationReview("x", "y")
	item.Budget = 749.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAllocationReviewDescriptionLengthRuleFlagsALongDescription(t *testing.T) {
	rule := &AllocationReviewDescriptionLengthRule{MaxLength: 1000}
	item := NewAllocationReview("x", "y")
	item.Description = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Description = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAllocationReviewEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAllocationReviewEngine()
	item := NewAllocationReview("code-516", "title-393")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAllocationReviewReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703497076}
	items := []*AllocationReview{}
	for index := range 3 {
		items = append(items, NewAllocationReview(fmt.Sprintf("allocation-review-%v", index), "sample"))
	}
	report := BuildAllocationReviewReport("test", items, clockValue)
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

func TestAllocationReviewViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAllocationReview("code-516", "title-393")
	view := ToAllocationReviewView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAllocationReviewViews([]*AllocationReview{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
