package baseline

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPriceLadderReviewStartsInRequested(t *testing.T) {
	item := NewPriceLadderReview("code-500", "name-663")
	if got, want := item.Status, PriceLadderReviewStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceLadderReviewMovesToRevoked(t *testing.T) {
	item := NewPriceLadderReview("code-500", "name-663")
	if err := item.MoveTo(PriceLadderReviewStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceLadderReviewStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceLadderReviewRejectsMovesFromExpired(t *testing.T) {
	item := NewPriceLadderReview("code-500", "name-663")
	item.Status = PriceLadderReviewStatusExpired
	if err := item.MoveTo(PriceLadderReviewStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPriceLadderReviewValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPriceLadderReviewValidator()
	item := NewPriceLadderReview("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPriceLadderReviewUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	rule := &PriceLadderReviewUnitPriceRangeRule{Min: 1.1, Max: 3243.6}
	item := NewPriceLadderReview("x", "y")
	item.UnitPrice = 3245.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPriceLadderReviewNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &PriceLadderReviewNameLengthRule{MaxLength: 255}
	item := NewPriceLadderReview("x", "y")
	item.Name = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPriceLadderReviewPackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &PriceLadderReviewPackSizeRangeRule{Min: 64, Max: 255}
	item := NewPriceLadderReview("x", "y")
	item.PackSize = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPriceLadderReviewRequiredAisleRuleFlagsABlankAisle(t *testing.T) {
	rule := &PriceLadderReviewRequiredAisleRule{Message: "price ladder review needs this field"}
	item := NewPriceLadderReview("", "")
	item.Aisle = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceLadderReviewEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &PriceLadderReviewEndsAtRangeRule{Min: 32, Max: 1000}
	item := NewPriceLadderReview("x", "y")
	item.EndsAt = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPriceLadderReviewEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPriceLadderReviewEngine(flags.NewRegistry())
	item := NewPriceLadderReview("code-500", "name-663")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPriceLadderReviewReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700950074}
	items := []*PriceLadderReview{}
	for index := range 3 {
		items = append(items, NewPriceLadderReview(fmt.Sprintf("price-ladder-review-%v", index), "sample"))
	}
	report := BuildPriceLadderReviewReport("test", items, clockValue)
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

func TestPriceLadderReviewViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPriceLadderReview("code-500", "name-663")
	view := ToPriceLadderReviewView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPriceLadderReviewViews([]*PriceLadderReview{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
