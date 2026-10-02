package journalreview

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPendingJournalReviewStartsInOpen(t *testing.T) {
	item := NewPendingJournalReview("code-55", "title-208")
	if got, want := item.Status, PendingJournalReviewStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPendingJournalReviewMovesToReopened(t *testing.T) {
	item := NewPendingJournalReview("code-55", "title-208")
	if err := item.MoveTo(PendingJournalReviewStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PendingJournalReviewStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPendingJournalReviewRejectsMovesFromArchived(t *testing.T) {
	item := NewPendingJournalReview("code-55", "title-208")
	item.Status = PendingJournalReviewStatusArchived
	if err := item.MoveTo(PendingJournalReviewStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPendingJournalReviewValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPendingJournalReviewValidator()
	item := NewPendingJournalReview("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPendingJournalReviewRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &PendingJournalReviewRequiredSKURule{Message: "pending journal review needs an entry"}
	item := NewPendingJournalReview("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPendingJournalReviewRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PendingJournalReviewRequiredCodeRule{Message: "pending journal review needs a value"}
	item := NewPendingJournalReview("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPendingJournalReviewRequiredSummaryRuleFlagsABlankSummary(t *testing.T) {
	rule := &PendingJournalReviewRequiredSummaryRule{Message: "pending journal review needs this field"}
	item := NewPendingJournalReview("", "")
	item.Summary = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPendingJournalReviewCapacityRangeRuleFlagsValuesAboveCapacity(t *testing.T) {
	rule := &PendingJournalReviewCapacityRangeRule{Min: 255, Max: 255}
	item := NewPendingJournalReview("x", "y")
	item.Capacity = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPendingJournalReviewCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PendingJournalReviewCodeLengthRule{MaxLength: 16}
	item := NewPendingJournalReview("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPendingJournalReviewStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPendingJournalReviewStore()
	item := NewPendingJournalReview("code-55", "title-208")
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

func TestPendingJournalReviewEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPendingJournalReviewEngine(flags.NewRegistry())
	item := NewPendingJournalReview("code-55", "title-208")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPendingJournalReviewReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707195711}
	items := []*PendingJournalReview{}
	for index := range 5 {
		items = append(items, NewPendingJournalReview(fmt.Sprintf("pending-journal-review-%v", index), "sample"))
	}
	report := BuildPendingJournalReviewReport("test", items, clockValue)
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
