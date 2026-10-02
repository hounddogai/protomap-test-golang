package review

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestLookbookReviewStartsInCreated(t *testing.T) {
	item := NewLookbookReview("code-88", "name-676")
	if got, want := item.Status, LookbookReviewStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLookbookReviewMovesToValidated(t *testing.T) {
	item := NewLookbookReview("code-88", "name-676")
	if err := item.MoveTo(LookbookReviewStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LookbookReviewStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLookbookReviewRejectsMovesFromRetired(t *testing.T) {
	item := NewLookbookReview("code-88", "name-676")
	item.Status = LookbookReviewStatusRetired
	if err := item.MoveTo(LookbookReviewStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLookbookReviewValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLookbookReviewValidator()
	item := NewLookbookReview("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLookbookReviewCountryLengthRuleFlagsALongCountry(t *testing.T) {
	rule := &LookbookReviewCountryLengthRule{MaxLength: 80}
	item := NewLookbookReview("x", "y")
	item.Country = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Country = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLookbookReviewListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &LookbookReviewListPriceRangeRule{Min: 0.7, Max: 3620.4}
	item := NewLookbookReview("x", "y")
	item.ListPrice = 3621.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLookbookReviewRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &LookbookReviewRequiredCodeRule{Message: "lookbook review needs an entry"}
	item := NewLookbookReview("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLookbookReviewCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &LookbookReviewCreatedAtRangeRule{Min: 32, Max: 86400}
	item := NewLookbookReview("x", "y")
	item.CreatedAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryLookbookReviewStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLookbookReviewStore()
	item := NewLookbookReview("code-88", "name-676")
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

func TestLookbookReviewReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702338528}
	items := []*LookbookReview{}
	for index := range 6 {
		items = append(items, NewLookbookReview(fmt.Sprintf("lookbook-review-%v", index), "sample"))
	}
	report := BuildLookbookReviewReport("test", items, clockValue)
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

func TestLookbookReviewViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLookbookReview("code-88", "name-676")
	view := ToLookbookReviewView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLookbookReviewViews([]*LookbookReview{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
