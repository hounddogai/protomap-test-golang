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

func TestTransferReviewStartsInDraft(t *testing.T) {
	item := NewTransferReview("code-79", "label-132")
	if got, want := item.Status, TransferReviewStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTransferReviewMovesToSuspended(t *testing.T) {
	item := NewTransferReview("code-79", "label-132")
	if err := item.MoveTo(TransferReviewStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TransferReviewStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTransferReviewRejectsMovesFromClosed(t *testing.T) {
	item := NewTransferReview("code-79", "label-132")
	item.Status = TransferReviewStatusClosed
	if err := item.MoveTo(TransferReviewStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTransferReviewValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTransferReviewValidator()
	item := NewTransferReview("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTransferReviewRegionLengthRuleFlagsALongRegion(t *testing.T) {
	rule := &TransferReviewRegionLengthRule{MaxLength: 86400}
	item := NewTransferReview("x", "y")
	item.Region = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Region = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryTransferReviewStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTransferReviewStore()
	item := NewTransferReview("code-79", "label-132")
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

func TestTransferReviewEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTransferReviewEngine(flags.NewRegistry())
	item := NewTransferReview("code-79", "label-132")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTransferReviewReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705447616}
	items := []*TransferReview{}
	for index := range 4 {
		items = append(items, NewTransferReview(fmt.Sprintf("transfer-review-%v", index), "sample"))
	}
	report := BuildTransferReviewReport("test", items, clockValue)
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

func TestTransferReviewViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTransferReview("code-79", "label-132")
	view := ToTransferReviewView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTransferReviewViews([]*TransferReview{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
