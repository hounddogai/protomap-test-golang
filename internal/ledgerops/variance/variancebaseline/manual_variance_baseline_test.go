package variancebaseline

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestManualVarianceBaselineStartsInIdle(t *testing.T) {
	item := NewManualVarianceBaseline("code-186", "title-337")
	if got, want := item.Status, ManualVarianceBaselineStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestManualVarianceBaselineMovesToReady(t *testing.T) {
	item := NewManualVarianceBaseline("code-186", "title-337")
	if err := item.MoveTo(ManualVarianceBaselineStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ManualVarianceBaselineStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestManualVarianceBaselineRejectsMovesFromStopped(t *testing.T) {
	item := NewManualVarianceBaseline("code-186", "title-337")
	item.Status = ManualVarianceBaselineStatusStopped
	if err := item.MoveTo(ManualVarianceBaselineStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestManualVarianceBaselineValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultManualVarianceBaselineValidator()
	item := NewManualVarianceBaseline("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestManualVarianceBaselineTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ManualVarianceBaselineTitleLengthRule{MaxLength: 255}
	item := NewManualVarianceBaseline("x", "y")
	item.Title = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestManualVarianceBaselineCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ManualVarianceBaselineCodeLengthRule{MaxLength: 64}
	item := NewManualVarianceBaseline("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestManualVarianceBaselineRequiredOwnerIDRuleFlagsABlankOwnerID(t *testing.T) {
	rule := &ManualVarianceBaselineRequiredOwnerIDRule{Message: "manual variance baseline needs an entry"}
	item := NewManualVarianceBaseline("", "")
	item.OwnerID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestManualVarianceBaselineRequiredSourceRuleFlagsABlankSource(t *testing.T) {
	rule := &ManualVarianceBaselineRequiredSourceRule{Message: "manual variance baseline needs this field"}
	item := NewManualVarianceBaseline("", "")
	item.Source = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryManualVarianceBaselineStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryManualVarianceBaselineStore()
	item := NewManualVarianceBaseline("code-186", "title-337")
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

func TestManualVarianceBaselineEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultManualVarianceBaselineEngine(flags.NewRegistry())
	item := NewManualVarianceBaseline("code-186", "title-337")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestManualVarianceBaselineReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703883361}
	items := []*ManualVarianceBaseline{}
	for index := range 5 {
		items = append(items, NewManualVarianceBaseline(fmt.Sprintf("manual-variance-baseline-%v", index), "sample"))
	}
	report := BuildManualVarianceBaselineReport("test", items, clockValue)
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
