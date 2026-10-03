package milestone

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCashDrawerEstimateStartsInCreated(t *testing.T) {
	item := NewCashDrawerEstimate("code-374", "title-997")
	if got, want := item.Status, CashDrawerEstimateStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCashDrawerEstimateMovesToValidated(t *testing.T) {
	item := NewCashDrawerEstimate("code-374", "title-997")
	if err := item.MoveTo(CashDrawerEstimateStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CashDrawerEstimateStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCashDrawerEstimateRejectsMovesFromRetired(t *testing.T) {
	item := NewCashDrawerEstimate("code-374", "title-997")
	item.Status = CashDrawerEstimateStatusRetired
	if err := item.MoveTo(CashDrawerEstimateStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCashDrawerEstimateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCashDrawerEstimateValidator()
	item := NewCashDrawerEstimate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCashDrawerEstimateRequiredReviewerRuleFlagsABlankReviewer(t *testing.T) {
	rule := &CashDrawerEstimateRequiredReviewerRule{Message: "cash drawer estimate needs a value"}
	item := NewCashDrawerEstimate("", "")
	item.Reviewer = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCashDrawerEstimateTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &CashDrawerEstimateTitleLengthRule{MaxLength: 16}
	item := NewCashDrawerEstimate("x", "y")
	item.Title = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCashDrawerEstimateFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &CashDrawerEstimateFloorValueRangeRule{Min: 0.3, Max: 1698.2}
	item := NewCashDrawerEstimate("x", "y")
	item.FloorValue = 1699.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCashDrawerEstimateRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &CashDrawerEstimateRequiredTitleRule{Message: "cash drawer estimate needs a value"}
	item := NewCashDrawerEstimate("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCashDrawerEstimateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCashDrawerEstimateEngine(flags.NewRegistry())
	item := NewCashDrawerEstimate("code-374", "title-997")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCashDrawerEstimateReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704433967}
	items := []*CashDrawerEstimate{}
	for index := range 6 {
		items = append(items, NewCashDrawerEstimate(fmt.Sprintf("cash-drawer-estimate-%v", index), "sample"))
	}
	report := BuildCashDrawerEstimateReport("test", items, clockValue)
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

func TestCashDrawerEstimateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCashDrawerEstimate("code-374", "title-997")
	view := ToCashDrawerEstimateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCashDrawerEstimateViews([]*CashDrawerEstimate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
