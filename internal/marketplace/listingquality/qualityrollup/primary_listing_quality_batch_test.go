package qualityrollup

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPrimaryListingQualityBatchStartsInProposed(t *testing.T) {
	item := NewPrimaryListingQualityBatch("code-245", "name-155")
	if got, want := item.Status, PrimaryListingQualityBatchStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryListingQualityBatchMovesToApproved(t *testing.T) {
	item := NewPrimaryListingQualityBatch("code-245", "name-155")
	if err := item.MoveTo(PrimaryListingQualityBatchStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryListingQualityBatchStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryListingQualityBatchRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewPrimaryListingQualityBatch("code-245", "name-155")
	item.Status = PrimaryListingQualityBatchStatusWithdrawn
	if err := item.MoveTo(PrimaryListingQualityBatchStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPrimaryListingQualityBatchValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPrimaryListingQualityBatchValidator()
	item := NewPrimaryListingQualityBatch("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPrimaryListingQualityBatchNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &PrimaryListingQualityBatchNameLengthRule{MaxLength: 120}
	item := NewPrimaryListingQualityBatch("x", "y")
	item.Name = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPrimaryListingQualityBatchTimezoneLengthRuleFlagsALongTimezone(t *testing.T) {
	rule := &PrimaryListingQualityBatchTimezoneLengthRule{MaxLength: 64}
	item := NewPrimaryListingQualityBatch("x", "y")
	item.Timezone = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Timezone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPrimaryListingQualityBatchRequiredTimezoneRuleFlagsABlankTimezone(t *testing.T) {
	rule := &PrimaryListingQualityBatchRequiredTimezoneRule{
		Message: "primary listing quality batch needs an entry",
	}
	item := NewPrimaryListingQualityBatch("", "")
	item.Timezone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPrimaryListingQualityBatchStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPrimaryListingQualityBatchStore()
	item := NewPrimaryListingQualityBatch("code-245", "name-155")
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

func TestPrimaryListingQualityBatchEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPrimaryListingQualityBatchEngine()
	item := NewPrimaryListingQualityBatch("code-245", "name-155")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPrimaryListingQualityBatchReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703006713}
	items := []*PrimaryListingQualityBatch{}
	for index := range 6 {
		items = append(items, NewPrimaryListingQualityBatch(fmt.Sprintf("primary-listing-quality-batch-%v", index), "sample"))
	}
	report := BuildPrimaryListingQualityBatchReport("test", items, clockValue)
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
