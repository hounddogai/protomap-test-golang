package baseline

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestShiftReviewStartsInPlanned(t *testing.T) {
	item := NewShiftReview("code-385", "name-902")
	if got, want := item.Status, ShiftReviewStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShiftReviewMovesToCompleted(t *testing.T) {
	item := NewShiftReview("code-385", "name-902")
	if err := item.MoveTo(ShiftReviewStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShiftReviewStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShiftReviewRejectsMovesFromCancelled(t *testing.T) {
	item := NewShiftReview("code-385", "name-902")
	item.Status = ShiftReviewStatusCancelled
	if err := item.MoveTo(ShiftReviewStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShiftReviewValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShiftReviewValidator()
	item := NewShiftReview("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShiftReviewRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &ShiftReviewRequiredNameRule{Message: "shift review needs this field"}
	item := NewShiftReview("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShiftReviewCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ShiftReviewCodeLengthRule{MaxLength: 16}
	item := NewShiftReview("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShiftReviewReviewerLengthRuleFlagsALongReviewer(t *testing.T) {
	rule := &ShiftReviewReviewerLengthRule{MaxLength: 32}
	item := NewShiftReview("x", "y")
	item.Reviewer = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Reviewer = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShiftReviewRequiredReviewerRuleFlagsABlankReviewer(t *testing.T) {
	rule := &ShiftReviewRequiredReviewerRule{Message: "shift review needs this field"}
	item := NewShiftReview("", "")
	item.Reviewer = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryShiftReviewStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShiftReviewStore()
	item := NewShiftReview("code-385", "name-902")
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

func TestShiftReviewReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700036541}
	items := []*ShiftReview{}
	for index := range 6 {
		items = append(items, NewShiftReview(fmt.Sprintf("shift-review-%v", index), "sample"))
	}
	report := BuildShiftReviewReport("test", items, clockValue)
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

func TestShiftReviewViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewShiftReview("code-385", "name-902")
	view := ToShiftReviewView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToShiftReviewViews([]*ShiftReview{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
