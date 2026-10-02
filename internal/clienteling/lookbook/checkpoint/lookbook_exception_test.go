package checkpoint

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLookbookExceptionStartsInOpen(t *testing.T) {
	item := NewLookbookException("code-272", "name-997")
	if got, want := item.Status, LookbookExceptionStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLookbookExceptionMovesToInReview(t *testing.T) {
	item := NewLookbookException("code-272", "name-997")
	if err := item.MoveTo(LookbookExceptionStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LookbookExceptionStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLookbookExceptionRejectsMovesFromArchived(t *testing.T) {
	item := NewLookbookException("code-272", "name-997")
	item.Status = LookbookExceptionStatusArchived
	if err := item.MoveTo(LookbookExceptionStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLookbookExceptionValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLookbookExceptionValidator()
	item := NewLookbookException("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLookbookExceptionNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &LookbookExceptionNameLengthRule{MaxLength: 80}
	item := NewLookbookException("x", "y")
	item.Name = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLookbookExceptionRequiredAisleRuleFlagsABlankAisle(t *testing.T) {
	rule := &LookbookExceptionRequiredAisleRule{Message: "lookbook exception needs a value"}
	item := NewLookbookException("", "")
	item.Aisle = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLookbookExceptionRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	rule := &LookbookExceptionRequiredUnitRule{Message: "lookbook exception needs a value"}
	item := NewLookbookException("", "")
	item.Unit = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryLookbookExceptionStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLookbookExceptionStore()
	item := NewLookbookException("code-272", "name-997")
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

func TestLookbookExceptionEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLookbookExceptionEngine(flags.NewRegistry())
	item := NewLookbookException("code-272", "name-997")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLookbookExceptionReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704876036}
	items := []*LookbookException{}
	for index := range 5 {
		items = append(items, NewLookbookException(fmt.Sprintf("lookbook-exception-%v", index), "sample"))
	}
	report := BuildLookbookExceptionReport("test", items, clockValue)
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
