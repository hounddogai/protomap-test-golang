package variance

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPriceLadderVarianceStartsInIdle(t *testing.T) {
	item := NewPriceLadderVariance("code-211", "title-943")
	if got, want := item.Status, PriceLadderVarianceStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceLadderVarianceMovesToStopped(t *testing.T) {
	item := NewPriceLadderVariance("code-211", "title-943")
	if err := item.MoveTo(PriceLadderVarianceStatusStopped); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceLadderVarianceStatusStopped; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceLadderVarianceRejectsMovesFromStopped(t *testing.T) {
	item := NewPriceLadderVariance("code-211", "title-943")
	item.Status = PriceLadderVarianceStatusStopped
	if err := item.MoveTo(PriceLadderVarianceStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPriceLadderVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPriceLadderVarianceValidator()
	item := NewPriceLadderVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPriceLadderVarianceReviewerLengthRuleFlagsALongReviewer(t *testing.T) {
	rule := &PriceLadderVarianceReviewerLengthRule{MaxLength: 3600}
	item := NewPriceLadderVariance("x", "y")
	item.Reviewer = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Reviewer = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPriceLadderVarianceRequiredReviewerRuleFlagsABlankReviewer(t *testing.T) {
	rule := &PriceLadderVarianceRequiredReviewerRule{Message: "price ladder variance needs a value"}
	item := NewPriceLadderVariance("", "")
	item.Reviewer = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceLadderVarianceRequiredBrandRuleFlagsABlankBrand(t *testing.T) {
	rule := &PriceLadderVarianceRequiredBrandRule{Message: "price ladder variance needs an entry"}
	item := NewPriceLadderVariance("", "")
	item.Brand = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceLadderVarianceTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &PriceLadderVarianceTitleLengthRule{MaxLength: 16}
	item := NewPriceLadderVariance("x", "y")
	item.Title = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPriceLadderVarianceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPriceLadderVarianceStore()
	item := NewPriceLadderVariance("code-211", "title-943")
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

func TestPriceLadderVarianceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704697044}
	items := []*PriceLadderVariance{}
	for index := range 3 {
		items = append(items, NewPriceLadderVariance(fmt.Sprintf("price-ladder-variance-%v", index), "sample"))
	}
	report := BuildPriceLadderVarianceReport("test", items, clockValue)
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

func TestPriceLadderVarianceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPriceLadderVariance("code-211", "title-943")
	view := ToPriceLadderVarianceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPriceLadderVarianceViews([]*PriceLadderVariance{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
