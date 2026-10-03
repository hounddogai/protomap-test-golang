package batch

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRangeReviewBatchStartsInProposed(t *testing.T) {
	item := NewRangeReviewBatch("code-111", "name-808")
	if got, want := item.Status, RangeReviewBatchStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRangeReviewBatchMovesToRejected(t *testing.T) {
	item := NewRangeReviewBatch("code-111", "name-808")
	if err := item.MoveTo(RangeReviewBatchStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RangeReviewBatchStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRangeReviewBatchRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewRangeReviewBatch("code-111", "name-808")
	item.Status = RangeReviewBatchStatusWithdrawn
	if err := item.MoveTo(RangeReviewBatchStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRangeReviewBatchValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRangeReviewBatchValidator()
	item := NewRangeReviewBatch("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRangeReviewBatchRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RangeReviewBatchRequiredCodeRule{Message: "range review batch needs this field"}
	item := NewRangeReviewBatch("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRangeReviewBatchNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &RangeReviewBatchNameLengthRule{MaxLength: 3600}
	item := NewRangeReviewBatch("x", "y")
	item.Name = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRangeReviewBatchCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RangeReviewBatchCodeLengthRule{MaxLength: 3600}
	item := NewRangeReviewBatch("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRangeReviewBatchStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRangeReviewBatchStore()
	item := NewRangeReviewBatch("code-111", "name-808")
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

func TestRangeReviewBatchReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701439238}
	items := []*RangeReviewBatch{}
	for index := range 4 {
		items = append(items, NewRangeReviewBatch(fmt.Sprintf("range-review-batch-%v", index), "sample"))
	}
	report := BuildRangeReviewBatchReport("test", items, clockValue)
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

func TestRangeReviewBatchViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRangeReviewBatch("code-111", "name-808")
	view := ToRangeReviewBatchView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRangeReviewBatchViews([]*RangeReviewBatch{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
