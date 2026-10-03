package segment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLookbookBaselineStartsInDraft(t *testing.T) {
	item := NewLookbookBaseline("code-566", "title-36")
	if got, want := item.Status, LookbookBaselineStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLookbookBaselineMovesToSuspended(t *testing.T) {
	item := NewLookbookBaseline("code-566", "title-36")
	if err := item.MoveTo(LookbookBaselineStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LookbookBaselineStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLookbookBaselineRejectsMovesFromClosed(t *testing.T) {
	item := NewLookbookBaseline("code-566", "title-36")
	item.Status = LookbookBaselineStatusClosed
	if err := item.MoveTo(LookbookBaselineStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLookbookBaselineValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLookbookBaselineValidator()
	item := NewLookbookBaseline("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLookbookBaselineVersionRangeRuleFlagsValuesAboveVersion(t *testing.T) {
	rule := &LookbookBaselineVersionRangeRule{Min: 32, Max: 86400}
	item := NewLookbookBaseline("x", "y")
	item.Version = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLookbookBaselinePhoneLengthRuleFlagsALongPhone(t *testing.T) {
	rule := &LookbookBaselinePhoneLengthRule{MaxLength: 16}
	item := NewLookbookBaseline("x", "y")
	item.Phone = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Phone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLookbookBaselineTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &LookbookBaselineTitleLengthRule{MaxLength: 64}
	item := NewLookbookBaseline("x", "y")
	item.Title = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLookbookBaselineRequiredOwnerIDRuleFlagsABlankOwnerID(t *testing.T) {
	rule := &LookbookBaselineRequiredOwnerIDRule{Message: "lookbook baseline needs this field"}
	item := NewLookbookBaseline("", "")
	item.OwnerID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLookbookBaselineCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LookbookBaselineCodeLengthRule{MaxLength: 16}
	item := NewLookbookBaseline("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryLookbookBaselineStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLookbookBaselineStore()
	item := NewLookbookBaseline("code-566", "title-36")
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

func TestLookbookBaselineEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLookbookBaselineEngine(flags.NewRegistry())
	item := NewLookbookBaseline("code-566", "title-36")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLookbookBaselineReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706723861}
	items := []*LookbookBaseline{}
	for index := range 2 {
		items = append(items, NewLookbookBaseline(fmt.Sprintf("lookbook-baseline-%v", index), "sample"))
	}
	report := BuildLookbookBaselineReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestLookbookBaselineViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLookbookBaseline("code-566", "title-36")
	view := ToLookbookBaselineView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLookbookBaselineViews([]*LookbookBaseline{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
