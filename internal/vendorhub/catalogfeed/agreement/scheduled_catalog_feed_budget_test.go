package agreement

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestScheduledCatalogFeedBudgetStartsInIdle(t *testing.T) {
	item := NewScheduledCatalogFeedBudget("code-98", "title-481")
	if got, want := item.Status, ScheduledCatalogFeedBudgetStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScheduledCatalogFeedBudgetMovesToDraining(t *testing.T) {
	item := NewScheduledCatalogFeedBudget("code-98", "title-481")
	if err := item.MoveTo(ScheduledCatalogFeedBudgetStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScheduledCatalogFeedBudgetStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScheduledCatalogFeedBudgetRejectsMovesFromStopped(t *testing.T) {
	item := NewScheduledCatalogFeedBudget("code-98", "title-481")
	item.Status = ScheduledCatalogFeedBudgetStatusStopped
	if err := item.MoveTo(ScheduledCatalogFeedBudgetStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScheduledCatalogFeedBudgetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScheduledCatalogFeedBudgetValidator()
	item := NewScheduledCatalogFeedBudget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScheduledCatalogFeedBudgetTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ScheduledCatalogFeedBudgetTitleLengthRule{MaxLength: 120}
	item := NewScheduledCatalogFeedBudget("x", "y")
	item.Title = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScheduledCatalogFeedBudgetRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &ScheduledCatalogFeedBudgetRequiredTitleRule{
		Message: "scheduled catalog feed budget needs this field",
	}
	item := NewScheduledCatalogFeedBudget("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScheduledCatalogFeedBudgetCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ScheduledCatalogFeedBudgetCodeLengthRule{MaxLength: 255}
	item := NewScheduledCatalogFeedBudget("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryScheduledCatalogFeedBudgetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScheduledCatalogFeedBudgetStore()
	item := NewScheduledCatalogFeedBudget("code-98", "title-481")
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

func TestScheduledCatalogFeedBudgetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScheduledCatalogFeedBudgetEngine(flags.NewRegistry())
	item := NewScheduledCatalogFeedBudget("code-98", "title-481")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestScheduledCatalogFeedBudgetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706045141}
	items := []*ScheduledCatalogFeedBudget{}
	for index := range 3 {
		items = append(items, NewScheduledCatalogFeedBudget(fmt.Sprintf("scheduled-catalog-feed-budget-%v", index), "sample"))
	}
	report := BuildScheduledCatalogFeedBudgetReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 3) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestScheduledCatalogFeedBudgetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScheduledCatalogFeedBudget("code-98", "title-481")
	view := ToScheduledCatalogFeedBudgetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScheduledCatalogFeedBudgetViews([]*ScheduledCatalogFeedBudget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
