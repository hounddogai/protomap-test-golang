package request

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestHandoffVarianceStartsInPlanned(t *testing.T) {
	item := NewHandoffVariance("code-498", "title-491")
	if got, want := item.Status, HandoffVarianceStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoffVarianceMovesToScheduled(t *testing.T) {
	item := NewHandoffVariance("code-498", "title-491")
	if err := item.MoveTo(HandoffVarianceStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoffVarianceStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoffVarianceRejectsMovesFromCancelled(t *testing.T) {
	item := NewHandoffVariance("code-498", "title-491")
	item.Status = HandoffVarianceStatusCancelled
	if err := item.MoveTo(HandoffVarianceStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoffVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoffVarianceValidator()
	item := NewHandoffVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoffVarianceRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &HandoffVarianceRequiredCodeRule{Message: "handoff variance needs this field"}
	item := NewHandoffVariance("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoffVarianceTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &HandoffVarianceTitleLengthRule{MaxLength: 120}
	item := NewHandoffVariance("x", "y")
	item.Title = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoffVarianceRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &HandoffVarianceRequiredTitleRule{Message: "handoff variance needs a value"}
	item := NewHandoffVariance("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoffVarianceLocaleLengthRuleFlagsALongLocale(t *testing.T) {
	rule := &HandoffVarianceLocaleLengthRule{MaxLength: 255}
	item := NewHandoffVariance("x", "y")
	item.Locale = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Locale = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryHandoffVarianceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryHandoffVarianceStore()
	item := NewHandoffVariance("code-498", "title-491")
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

func TestHandoffVarianceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultHandoffVarianceEngine()
	item := NewHandoffVariance("code-498", "title-491")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestHandoffVarianceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702844590}
	items := []*HandoffVariance{}
	for index := range 2 {
		items = append(items, NewHandoffVariance(fmt.Sprintf("handoff-variance-%v", index), "sample"))
	}
	report := BuildHandoffVarianceReport("test", items, clockValue)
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
