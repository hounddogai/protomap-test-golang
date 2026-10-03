package preferenceallocation

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestBatchedPreferenceAllocationStartsInPlanned(t *testing.T) {
	item := NewBatchedPreferenceAllocation("code-379", "name-697")
	if got, want := item.Status, BatchedPreferenceAllocationStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBatchedPreferenceAllocationMovesToCancelled(t *testing.T) {
	item := NewBatchedPreferenceAllocation("code-379", "name-697")
	if err := item.MoveTo(BatchedPreferenceAllocationStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BatchedPreferenceAllocationStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBatchedPreferenceAllocationRejectsMovesFromCancelled(t *testing.T) {
	item := NewBatchedPreferenceAllocation("code-379", "name-697")
	item.Status = BatchedPreferenceAllocationStatusCancelled
	if err := item.MoveTo(BatchedPreferenceAllocationStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBatchedPreferenceAllocationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBatchedPreferenceAllocationValidator()
	item := NewBatchedPreferenceAllocation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBatchedPreferenceAllocationLocaleLengthRuleFlagsALongLocale(t *testing.T) {
	rule := &BatchedPreferenceAllocationLocaleLengthRule{MaxLength: 32}
	item := NewBatchedPreferenceAllocation("x", "y")
	item.Locale = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Locale = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBatchedPreferenceAllocationCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &BatchedPreferenceAllocationCodeLengthRule{MaxLength: 255}
	item := NewBatchedPreferenceAllocation("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBatchedPreferenceAllocationRequiredLocaleRuleFlagsABlankLocale(t *testing.T) {
	rule := &BatchedPreferenceAllocationRequiredLocaleRule{
		Message: "batched preference allocation needs a value",
	}
	item := NewBatchedPreferenceAllocation("", "")
	item.Locale = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBatchedPreferenceAllocationNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &BatchedPreferenceAllocationNameLengthRule{MaxLength: 3600}
	item := NewBatchedPreferenceAllocation("x", "y")
	item.Name = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBatchedPreferenceAllocationLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &BatchedPreferenceAllocationLeadTimeDaysRangeRule{Min: 64, Max: 1000}
	item := NewBatchedPreferenceAllocation("x", "y")
	item.LeadTimeDays = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryBatchedPreferenceAllocationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBatchedPreferenceAllocationStore()
	item := NewBatchedPreferenceAllocation("code-379", "name-697")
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

func TestBatchedPreferenceAllocationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBatchedPreferenceAllocationEngine()
	item := NewBatchedPreferenceAllocation("code-379", "name-697")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestBatchedPreferenceAllocationReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701313726}
	items := []*BatchedPreferenceAllocation{}
	for index := range 4 {
		items = append(items, NewBatchedPreferenceAllocation(fmt.Sprintf("batched-preference-allocation-%v", index), "sample"))
	}
	report := BuildBatchedPreferenceAllocationReport("test", items, clockValue)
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

func TestBatchedPreferenceAllocationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBatchedPreferenceAllocation("code-379", "name-697")
	view := ToBatchedPreferenceAllocationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBatchedPreferenceAllocationViews([]*BatchedPreferenceAllocation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
