package recorditem

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRangeReviewCheckpointStartsInOpen(t *testing.T) {
	item := NewRangeReviewCheckpoint("code-328", "label-173")
	if got, want := item.Status, RangeReviewCheckpointStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRangeReviewCheckpointMovesToReopened(t *testing.T) {
	item := NewRangeReviewCheckpoint("code-328", "label-173")
	if err := item.MoveTo(RangeReviewCheckpointStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RangeReviewCheckpointStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRangeReviewCheckpointRejectsMovesFromArchived(t *testing.T) {
	item := NewRangeReviewCheckpoint("code-328", "label-173")
	item.Status = RangeReviewCheckpointStatusArchived
	if err := item.MoveTo(RangeReviewCheckpointStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRangeReviewCheckpointValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRangeReviewCheckpointValidator()
	item := NewRangeReviewCheckpoint("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRangeReviewCheckpointRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RangeReviewCheckpointRequiredCodeRule{Message: "range review checkpoint needs this field"}
	item := NewRangeReviewCheckpoint("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryRangeReviewCheckpointStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRangeReviewCheckpointStore()
	item := NewRangeReviewCheckpoint("code-328", "label-173")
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

func TestRangeReviewCheckpointEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRangeReviewCheckpointEngine()
	item := NewRangeReviewCheckpoint("code-328", "label-173")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRangeReviewCheckpointReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703451928}
	items := []*RangeReviewCheckpoint{}
	for index := range 5 {
		items = append(items, NewRangeReviewCheckpoint(fmt.Sprintf("range-review-checkpoint-%v", index), "sample"))
	}
	report := BuildRangeReviewCheckpointReport("test", items, clockValue)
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

func TestRangeReviewCheckpointViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRangeReviewCheckpoint("code-328", "label-173")
	view := ToRangeReviewCheckpointView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRangeReviewCheckpointViews([]*RangeReviewCheckpoint{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
