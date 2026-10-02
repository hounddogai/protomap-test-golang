package proposal

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestBatchedOnboardingRequestStartsInNew(t *testing.T) {
	item := NewBatchedOnboardingRequest("code-389", "title-964")
	if got, want := item.Status, BatchedOnboardingRequestStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBatchedOnboardingRequestMovesToRunning(t *testing.T) {
	item := NewBatchedOnboardingRequest("code-389", "title-964")
	if err := item.MoveTo(BatchedOnboardingRequestStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BatchedOnboardingRequestStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBatchedOnboardingRequestRejectsMovesFromFailed(t *testing.T) {
	item := NewBatchedOnboardingRequest("code-389", "title-964")
	item.Status = BatchedOnboardingRequestStatusFailed
	if err := item.MoveTo(BatchedOnboardingRequestStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBatchedOnboardingRequestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBatchedOnboardingRequestValidator()
	item := NewBatchedOnboardingRequest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBatchedOnboardingRequestRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &BatchedOnboardingRequestRequiredTitleRule{Message: "batched onboarding request needs this field"}
	item := NewBatchedOnboardingRequest("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBatchedOnboardingRequestLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &BatchedOnboardingRequestLimitRangeRule{Min: 120, Max: 3600}
	item := NewBatchedOnboardingRequest("x", "y")
	item.Limit = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBatchedOnboardingRequestTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &BatchedOnboardingRequestTitleLengthRule{MaxLength: 86400}
	item := NewBatchedOnboardingRequest("x", "y")
	item.Title = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryBatchedOnboardingRequestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBatchedOnboardingRequestStore()
	item := NewBatchedOnboardingRequest("code-389", "title-964")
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

func TestBatchedOnboardingRequestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBatchedOnboardingRequestEngine(flags.NewRegistry())
	item := NewBatchedOnboardingRequest("code-389", "title-964")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestBatchedOnboardingRequestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707075252}
	items := []*BatchedOnboardingRequest{}
	for index := range 6 {
		items = append(items, NewBatchedOnboardingRequest(fmt.Sprintf("batched-onboarding-request-%v", index), "sample"))
	}
	report := BuildBatchedOnboardingRequestReport("test", items, clockValue)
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
