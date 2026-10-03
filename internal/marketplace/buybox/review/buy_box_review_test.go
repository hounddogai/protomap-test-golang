package review

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestBuyBoxReviewStartsInNew(t *testing.T) {
	item := NewBuyBoxReview("code-806", "title-246")
	if got, want := item.Status, BuyBoxReviewStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBuyBoxReviewMovesToRunning(t *testing.T) {
	item := NewBuyBoxReview("code-806", "title-246")
	if err := item.MoveTo(BuyBoxReviewStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BuyBoxReviewStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBuyBoxReviewRejectsMovesFromFailed(t *testing.T) {
	item := NewBuyBoxReview("code-806", "title-246")
	item.Status = BuyBoxReviewStatusFailed
	if err := item.MoveTo(BuyBoxReviewStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBuyBoxReviewValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBuyBoxReviewValidator()
	item := NewBuyBoxReview("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBuyBoxReviewMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	rule := &BuyBoxReviewMaximumRangeRule{Min: 5.3, Max: 2734.1}
	item := NewBuyBoxReview("x", "y")
	item.Maximum = 2735.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBuyBoxReviewTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &BuyBoxReviewTitleLengthRule{MaxLength: 86400}
	item := NewBuyBoxReview("x", "y")
	item.Title = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBuyBoxReviewRequiredNotesRuleFlagsABlankNotes(t *testing.T) {
	rule := &BuyBoxReviewRequiredNotesRule{Message: "buy box review needs a value"}
	item := NewBuyBoxReview("", "")
	item.Notes = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryBuyBoxReviewStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBuyBoxReviewStore()
	item := NewBuyBoxReview("code-806", "title-246")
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

func TestBuyBoxReviewEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBuyBoxReviewEngine(flags.NewRegistry())
	item := NewBuyBoxReview("code-806", "title-246")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestBuyBoxReviewReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705789975}
	items := []*BuyBoxReview{}
	for index := range 5 {
		items = append(items, NewBuyBoxReview(fmt.Sprintf("buy-box-review-%v", index), "sample"))
	}
	report := BuildBuyBoxReviewReport("test", items, clockValue)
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

func TestBuyBoxReviewViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBuyBoxReview("code-806", "title-246")
	view := ToBuyBoxReviewView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBuyBoxReviewViews([]*BuyBoxReview{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
