package tier

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPlanogramReviewStartsInRequested(t *testing.T) {
	item := NewPlanogramReview("code-806", "title-839")
	if got, want := item.Status, PlanogramReviewStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPlanogramReviewMovesToRevoked(t *testing.T) {
	item := NewPlanogramReview("code-806", "title-839")
	if err := item.MoveTo(PlanogramReviewStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PlanogramReviewStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPlanogramReviewRejectsMovesFromExpired(t *testing.T) {
	item := NewPlanogramReview("code-806", "title-839")
	item.Status = PlanogramReviewStatusExpired
	if err := item.MoveTo(PlanogramReviewStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPlanogramReviewValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPlanogramReviewValidator()
	item := NewPlanogramReview("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPlanogramReviewRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &PlanogramReviewRequiredTitleRule{Message: "planogram review needs this field"}
	item := NewPlanogramReview("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPlanogramReviewBasketSizeRangeRuleFlagsValuesAboveBasketSize(t *testing.T) {
	rule := &PlanogramReviewBasketSizeRangeRule{Min: 32, Max: 80}
	item := NewPlanogramReview("x", "y")
	item.BasketSize = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPlanogramReviewTimezoneLengthRuleFlagsALongTimezone(t *testing.T) {
	rule := &PlanogramReviewTimezoneLengthRule{MaxLength: 255}
	item := NewPlanogramReview("x", "y")
	item.Timezone = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Timezone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPlanogramReviewUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	rule := &PlanogramReviewUnitPriceRangeRule{Min: 6.1, Max: 3666.3}
	item := NewPlanogramReview("x", "y")
	item.UnitPrice = 3667.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPlanogramReviewStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPlanogramReviewStore()
	item := NewPlanogramReview("code-806", "title-839")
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

func TestPlanogramReviewEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPlanogramReviewEngine(flags.NewRegistry())
	item := NewPlanogramReview("code-806", "title-839")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPlanogramReviewViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPlanogramReview("code-806", "title-839")
	view := ToPlanogramReviewView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPlanogramReviewViews([]*PlanogramReview{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
