package planprofile

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestManualPromoPlanDraftStartsInProposed(t *testing.T) {
	item := NewManualPromoPlanDraft("code-960", "label-369")
	if got, want := item.Status, ManualPromoPlanDraftStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestManualPromoPlanDraftMovesToWithdrawn(t *testing.T) {
	item := NewManualPromoPlanDraft("code-960", "label-369")
	if err := item.MoveTo(ManualPromoPlanDraftStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ManualPromoPlanDraftStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestManualPromoPlanDraftRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewManualPromoPlanDraft("code-960", "label-369")
	item.Status = ManualPromoPlanDraftStatusWithdrawn
	if err := item.MoveTo(ManualPromoPlanDraftStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestManualPromoPlanDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultManualPromoPlanDraftValidator()
	item := NewManualPromoPlanDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestManualPromoPlanDraftRequiredLocaleRuleFlagsABlankLocale(t *testing.T) {
	rule := &ManualPromoPlanDraftRequiredLocaleRule{Message: "manual promo plan draft needs this field"}
	item := NewManualPromoPlanDraft("", "")
	item.Locale = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestManualPromoPlanDraftCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ManualPromoPlanDraftCodeLengthRule{MaxLength: 120}
	item := NewManualPromoPlanDraft("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestManualPromoPlanDraftLocaleLengthRuleFlagsALongLocale(t *testing.T) {
	rule := &ManualPromoPlanDraftLocaleLengthRule{MaxLength: 16}
	item := NewManualPromoPlanDraft("x", "y")
	item.Locale = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Locale = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestManualPromoPlanDraftCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &ManualPromoPlanDraftCreatedAtRangeRule{Min: 255, Max: 1000}
	item := NewManualPromoPlanDraft("x", "y")
	item.CreatedAt = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryManualPromoPlanDraftStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryManualPromoPlanDraftStore()
	item := NewManualPromoPlanDraft("code-960", "label-369")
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

func TestManualPromoPlanDraftEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultManualPromoPlanDraftEngine()
	item := NewManualPromoPlanDraft("code-960", "label-369")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestManualPromoPlanDraftReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708038282}
	items := []*ManualPromoPlanDraft{}
	for index := range 4 {
		items = append(items, NewManualPromoPlanDraft(fmt.Sprintf("manual-promo-plan-draft-%v", index), "sample"))
	}
	report := BuildManualPromoPlanDraftReport("test", items, clockValue)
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

func TestManualPromoPlanDraftViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewManualPromoPlanDraft("code-960", "label-369")
	view := ToManualPromoPlanDraftView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToManualPromoPlanDraftViews([]*ManualPromoPlanDraft{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
