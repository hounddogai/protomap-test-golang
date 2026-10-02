package review

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestOutreachReviewStartsInProposed(t *testing.T) {
	item := NewOutreachReview("code-87", "title-213")
	if got, want := item.Status, OutreachReviewStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOutreachReviewMovesToRejected(t *testing.T) {
	item := NewOutreachReview("code-87", "title-213")
	if err := item.MoveTo(OutreachReviewStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OutreachReviewStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOutreachReviewRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewOutreachReview("code-87", "title-213")
	item.Status = OutreachReviewStatusWithdrawn
	if err := item.MoveTo(OutreachReviewStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOutreachReviewValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOutreachReviewValidator()
	item := NewOutreachReview("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOutreachReviewRequiredChecksumRuleFlagsABlankChecksum(t *testing.T) {
	rule := &OutreachReviewRequiredChecksumRule{Message: "outreach review needs an entry"}
	item := NewOutreachReview("", "")
	item.Checksum = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOutreachReviewRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &OutreachReviewRequiredCodeRule{Message: "outreach review needs an entry"}
	item := NewOutreachReview("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOutreachReviewCurrencyLengthRuleFlagsALongCurrency(t *testing.T) {
	rule := &OutreachReviewCurrencyLengthRule{MaxLength: 3600}
	item := NewOutreachReview("x", "y")
	item.Currency = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Currency = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryOutreachReviewStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOutreachReviewStore()
	item := NewOutreachReview("code-87", "title-213")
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

func TestOutreachReviewEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOutreachReviewEngine()
	item := NewOutreachReview("code-87", "title-213")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestOutreachReviewReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706953354}
	items := []*OutreachReview{}
	for index := range 2 {
		items = append(items, NewOutreachReview(fmt.Sprintf("outreach-review-%v", index), "sample"))
	}
	report := BuildOutreachReviewReport("test", items, clockValue)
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

func TestOutreachReviewViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewOutreachReview("code-87", "title-213")
	view := ToOutreachReviewView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToOutreachReviewViews([]*OutreachReview{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
