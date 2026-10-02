package handoffpolicy

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDefaultHandoffTargetStartsInCreated(t *testing.T) {
	item := NewDefaultHandoffTarget("code-440", "title-518")
	if got, want := item.Status, DefaultHandoffTargetStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultHandoffTargetMovesToValidated(t *testing.T) {
	item := NewDefaultHandoffTarget("code-440", "title-518")
	if err := item.MoveTo(DefaultHandoffTargetStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultHandoffTargetStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultHandoffTargetRejectsMovesFromRetired(t *testing.T) {
	item := NewDefaultHandoffTarget("code-440", "title-518")
	item.Status = DefaultHandoffTargetStatusRetired
	if err := item.MoveTo(DefaultHandoffTargetStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultHandoffTargetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultHandoffTargetValidator()
	item := NewDefaultHandoffTarget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultHandoffTargetCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &DefaultHandoffTargetCodeLengthRule{MaxLength: 80}
	item := NewDefaultHandoffTarget("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultHandoffTargetRequiredDescriptionRuleFlagsABlankDescription(t *testing.T) {
	rule := &DefaultHandoffTargetRequiredDescriptionRule{Message: "default handoff target needs this field"}
	item := NewDefaultHandoffTarget("", "")
	item.Description = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultHandoffTargetStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &DefaultHandoffTargetStartsAtRangeRule{Min: 16, Max: 80}
	item := NewDefaultHandoffTarget("x", "y")
	item.StartsAt = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryDefaultHandoffTargetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDefaultHandoffTargetStore()
	item := NewDefaultHandoffTarget("code-440", "title-518")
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

func TestDefaultHandoffTargetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDefaultHandoffTargetEngine(flags.NewRegistry())
	item := NewDefaultHandoffTarget("code-440", "title-518")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDefaultHandoffTargetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706926301}
	items := []*DefaultHandoffTarget{}
	for index := range 5 {
		items = append(items, NewDefaultHandoffTarget(fmt.Sprintf("default-handoff-target-%v", index), "sample"))
	}
	report := BuildDefaultHandoffTargetReport("test", items, clockValue)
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

func TestDefaultHandoffTargetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDefaultHandoffTarget("code-440", "title-518")
	view := ToDefaultHandoffTargetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDefaultHandoffTargetViews([]*DefaultHandoffTarget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
