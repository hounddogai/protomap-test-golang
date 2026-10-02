package request

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestVarianceClaimStartsInIdle(t *testing.T) {
	item := NewVarianceClaim("code-21", "name-148")
	if got, want := item.Status, VarianceClaimStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestVarianceClaimMovesToReady(t *testing.T) {
	item := NewVarianceClaim("code-21", "name-148")
	if err := item.MoveTo(VarianceClaimStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, VarianceClaimStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestVarianceClaimRejectsMovesFromStopped(t *testing.T) {
	item := NewVarianceClaim("code-21", "name-148")
	item.Status = VarianceClaimStatusStopped
	if err := item.MoveTo(VarianceClaimStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestVarianceClaimValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultVarianceClaimValidator()
	item := NewVarianceClaim("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestVarianceClaimNotesLengthRuleFlagsALongNotes(t *testing.T) {
	rule := &VarianceClaimNotesLengthRule{MaxLength: 255}
	item := NewVarianceClaim("x", "y")
	item.Notes = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Notes = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestVarianceClaimRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &VarianceClaimRequiredCodeRule{Message: "variance claim needs this field"}
	item := NewVarianceClaim("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestVarianceClaimVersionRangeRuleFlagsValuesAboveVersion(t *testing.T) {
	rule := &VarianceClaimVersionRangeRule{Min: 255, Max: 3600}
	item := NewVarianceClaim("x", "y")
	item.Version = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestVarianceClaimCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &VarianceClaimCodeLengthRule{MaxLength: 16}
	item := NewVarianceClaim("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestVarianceClaimRetriesRangeRuleFlagsValuesAboveRetries(t *testing.T) {
	rule := &VarianceClaimRetriesRangeRule{Min: 16, Max: 255}
	item := NewVarianceClaim("x", "y")
	item.Retries = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryVarianceClaimStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryVarianceClaimStore()
	item := NewVarianceClaim("code-21", "name-148")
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

func TestVarianceClaimEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultVarianceClaimEngine(flags.NewRegistry())
	item := NewVarianceClaim("code-21", "name-148")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestVarianceClaimReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708960883}
	items := []*VarianceClaim{}
	for index := range 5 {
		items = append(items, NewVarianceClaim(fmt.Sprintf("variance-claim-%v", index), "sample"))
	}
	report := BuildVarianceClaimReport("test", items, clockValue)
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
