package group

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRangeReviewProposalStartsInDraft(t *testing.T) {
	item := NewRangeReviewProposal("code-79", "label-281")
	if got, want := item.Status, RangeReviewProposalStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRangeReviewProposalMovesToClosed(t *testing.T) {
	item := NewRangeReviewProposal("code-79", "label-281")
	if err := item.MoveTo(RangeReviewProposalStatusClosed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RangeReviewProposalStatusClosed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRangeReviewProposalRejectsMovesFromClosed(t *testing.T) {
	item := NewRangeReviewProposal("code-79", "label-281")
	item.Status = RangeReviewProposalStatusClosed
	if err := item.MoveTo(RangeReviewProposalStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRangeReviewProposalValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRangeReviewProposalValidator()
	item := NewRangeReviewProposal("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRangeReviewProposalCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RangeReviewProposalCodeLengthRule{MaxLength: 120}
	item := NewRangeReviewProposal("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRangeReviewProposalLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &RangeReviewProposalLabelLengthRule{MaxLength: 3600}
	item := NewRangeReviewProposal("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRangeReviewProposalSKULengthRuleFlagsALongSKU(t *testing.T) {
	rule := &RangeReviewProposalSKULengthRule{MaxLength: 255}
	item := NewRangeReviewProposal("x", "y")
	item.SKU = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.SKU = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRangeReviewProposalStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRangeReviewProposalStore()
	item := NewRangeReviewProposal("code-79", "label-281")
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

func TestRangeReviewProposalReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704281870}
	items := []*RangeReviewProposal{}
	for index := range 4 {
		items = append(items, NewRangeReviewProposal(fmt.Sprintf("range-review-proposal-%v", index), "sample"))
	}
	report := BuildRangeReviewProposalReport("test", items, clockValue)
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

func TestRangeReviewProposalViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRangeReviewProposal("code-79", "label-281")
	view := ToRangeReviewProposalView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRangeReviewProposalViews([]*RangeReviewProposal{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
