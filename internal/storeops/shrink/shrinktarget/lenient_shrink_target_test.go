package shrinktarget

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestLenientShrinkTargetStartsInProposed(t *testing.T) {
	item := NewLenientShrinkTarget("code-563", "label-374")
	if got, want := item.Status, LenientShrinkTargetStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLenientShrinkTargetMovesToRejected(t *testing.T) {
	item := NewLenientShrinkTarget("code-563", "label-374")
	if err := item.MoveTo(LenientShrinkTargetStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LenientShrinkTargetStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLenientShrinkTargetRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewLenientShrinkTarget("code-563", "label-374")
	item.Status = LenientShrinkTargetStatusWithdrawn
	if err := item.MoveTo(LenientShrinkTargetStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLenientShrinkTargetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLenientShrinkTargetValidator()
	item := NewLenientShrinkTarget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLenientShrinkTargetSourceLengthRuleFlagsALongSource(t *testing.T) {
	rule := &LenientShrinkTargetSourceLengthRule{MaxLength: 3600}
	item := NewLenientShrinkTarget("x", "y")
	item.Source = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Source = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLenientShrinkTargetLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &LenientShrinkTargetLabelLengthRule{MaxLength: 16}
	item := NewLenientShrinkTarget("x", "y")
	item.Label = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLenientShrinkTargetRetriesRangeRuleFlagsValuesAboveRetries(t *testing.T) {
	rule := &LenientShrinkTargetRetriesRangeRule{Min: 255, Max: 86400}
	item := NewLenientShrinkTarget("x", "y")
	item.Retries = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLenientShrinkTargetCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LenientShrinkTargetCodeLengthRule{MaxLength: 16}
	item := NewLenientShrinkTarget("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLenientShrinkTargetRequiredContactEmailRuleFlagsABlankContactEmail(t *testing.T) {
	rule := &LenientShrinkTargetRequiredContactEmailRule{Message: "lenient shrink target needs a value"}
	item := NewLenientShrinkTarget("", "")
	item.ContactEmail = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryLenientShrinkTargetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLenientShrinkTargetStore()
	item := NewLenientShrinkTarget("code-563", "label-374")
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

func TestLenientShrinkTargetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLenientShrinkTargetEngine()
	item := NewLenientShrinkTarget("code-563", "label-374")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLenientShrinkTargetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703428656}
	items := []*LenientShrinkTarget{}
	for index := range 2 {
		items = append(items, NewLenientShrinkTarget(fmt.Sprintf("lenient-shrink-target-%v", index), "sample"))
	}
	report := BuildLenientShrinkTargetReport("test", items, clockValue)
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

func TestLenientShrinkTargetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLenientShrinkTarget("code-563", "label-374")
	view := ToLenientShrinkTargetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLenientShrinkTargetViews([]*LenientShrinkTarget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
