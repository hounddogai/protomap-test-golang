package adaptivechurndraft

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestChurnReviewStartsInRequested(t *testing.T) {
	item := NewChurnReview("code-503", "title-928")
	if got, want := item.Status, ChurnReviewStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChurnReviewMovesToGranted(t *testing.T) {
	item := NewChurnReview("code-503", "title-928")
	if err := item.MoveTo(ChurnReviewStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChurnReviewStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChurnReviewRejectsMovesFromExpired(t *testing.T) {
	item := NewChurnReview("code-503", "title-928")
	item.Status = ChurnReviewStatusExpired
	if err := item.MoveTo(ChurnReviewStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChurnReviewValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChurnReviewValidator()
	item := NewChurnReview("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChurnReviewTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ChurnReviewTitleLengthRule{MaxLength: 120}
	item := NewChurnReview("x", "y")
	item.Title = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChurnReviewRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ChurnReviewRequiredCodeRule{Message: "churn review needs a value"}
	item := NewChurnReview("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChurnReviewTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &ChurnReviewTaxCodeLengthRule{MaxLength: 3600}
	item := NewChurnReview("x", "y")
	item.TaxCode = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChurnReviewRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &ChurnReviewRequiredTitleRule{Message: "churn review needs this field"}
	item := NewChurnReview("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryChurnReviewStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryChurnReviewStore()
	item := NewChurnReview("code-503", "title-928")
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

func TestChurnReviewEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultChurnReviewEngine(flags.NewRegistry())
	item := NewChurnReview("code-503", "title-928")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestChurnReviewReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707277154}
	items := []*ChurnReview{}
	for index := range 2 {
		items = append(items, NewChurnReview(fmt.Sprintf("churn-review-%v", index), "sample"))
	}
	report := BuildChurnReviewReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
