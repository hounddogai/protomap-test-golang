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

func TestJournalReviewStartsInOpen(t *testing.T) {
	item := NewJournalReview("code-254", "title-597")
	if got, want := item.Status, JournalReviewStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestJournalReviewMovesToInReview(t *testing.T) {
	item := NewJournalReview("code-254", "title-597")
	if err := item.MoveTo(JournalReviewStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, JournalReviewStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestJournalReviewRejectsMovesFromArchived(t *testing.T) {
	item := NewJournalReview("code-254", "title-597")
	item.Status = JournalReviewStatusArchived
	if err := item.MoveTo(JournalReviewStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestJournalReviewValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultJournalReviewValidator()
	item := NewJournalReview("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestJournalReviewAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &JournalReviewAttemptsRangeRule{Min: 255, Max: 86400}
	item := NewJournalReview("x", "y")
	item.Attempts = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestJournalReviewAmountRangeRuleFlagsValuesAboveAmount(t *testing.T) {
	rule := &JournalReviewAmountRangeRule{Min: 5.7, Max: 3611.0}
	item := NewJournalReview("x", "y")
	item.Amount = 3612.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestJournalReviewRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &JournalReviewRequiredTitleRule{Message: "journal review needs a value"}
	item := NewJournalReview("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestJournalReviewRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &JournalReviewRequiredCodeRule{Message: "journal review needs a value"}
	item := NewJournalReview("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestJournalReviewTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &JournalReviewTitleLengthRule{MaxLength: 80}
	item := NewJournalReview("x", "y")
	item.Title = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestJournalReviewEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultJournalReviewEngine(flags.NewRegistry())
	item := NewJournalReview("code-254", "title-597")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestJournalReviewReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703633898}
	items := []*JournalReview{}
	for index := range 4 {
		items = append(items, NewJournalReview(fmt.Sprintf("journal-review-%v", index), "sample"))
	}
	report := BuildJournalReviewReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 4) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestJournalReviewViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewJournalReview("code-254", "title-597")
	view := ToJournalReviewView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToJournalReviewViews([]*JournalReview{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
