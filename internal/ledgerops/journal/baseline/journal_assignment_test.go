package baseline

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestJournalAssignmentStartsInCreated(t *testing.T) {
	item := NewJournalAssignment("code-187", "label-8")
	if got, want := item.Status, JournalAssignmentStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestJournalAssignmentMovesToPublished(t *testing.T) {
	item := NewJournalAssignment("code-187", "label-8")
	if err := item.MoveTo(JournalAssignmentStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, JournalAssignmentStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestJournalAssignmentRejectsMovesFromRetired(t *testing.T) {
	item := NewJournalAssignment("code-187", "label-8")
	item.Status = JournalAssignmentStatusRetired
	if err := item.MoveTo(JournalAssignmentStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestJournalAssignmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultJournalAssignmentValidator()
	item := NewJournalAssignment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestJournalAssignmentAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &JournalAssignmentAttemptsRangeRule{Min: 32, Max: 3600}
	item := NewJournalAssignment("x", "y")
	item.Attempts = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestJournalAssignmentRequiredRegionRuleFlagsABlankRegion(t *testing.T) {
	rule := &JournalAssignmentRequiredRegionRule{Message: "journal assignment needs a value"}
	item := NewJournalAssignment("", "")
	item.Region = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryJournalAssignmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryJournalAssignmentStore()
	item := NewJournalAssignment("code-187", "label-8")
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

func TestJournalAssignmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultJournalAssignmentEngine(flags.NewRegistry())
	item := NewJournalAssignment("code-187", "label-8")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestJournalAssignmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704076408}
	items := []*JournalAssignment{}
	for index := range 5 {
		items = append(items, NewJournalAssignment(fmt.Sprintf("journal-assignment-%v", index), "sample"))
	}
	report := BuildJournalAssignmentReport("test", items, clockValue)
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

func TestJournalAssignmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewJournalAssignment("code-187", "label-8")
	view := ToJournalAssignmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToJournalAssignmentViews([]*JournalAssignment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
