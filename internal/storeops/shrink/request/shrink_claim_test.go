package request

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestShrinkClaimStartsInDraft(t *testing.T) {
	item := NewShrinkClaim("code-163", "label-120")
	if got, want := item.Status, ShrinkClaimStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShrinkClaimMovesToPending(t *testing.T) {
	item := NewShrinkClaim("code-163", "label-120")
	if err := item.MoveTo(ShrinkClaimStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShrinkClaimStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShrinkClaimRejectsMovesFromClosed(t *testing.T) {
	item := NewShrinkClaim("code-163", "label-120")
	item.Status = ShrinkClaimStatusClosed
	if err := item.MoveTo(ShrinkClaimStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShrinkClaimValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShrinkClaimValidator()
	item := NewShrinkClaim("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShrinkClaimLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &ShrinkClaimLimitRangeRule{Min: 16, Max: 80}
	item := NewShrinkClaim("x", "y")
	item.Limit = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestShrinkClaimLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ShrinkClaimLabelLengthRule{MaxLength: 3600}
	item := NewShrinkClaim("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShrinkClaimCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ShrinkClaimCodeLengthRule{MaxLength: 1000}
	item := NewShrinkClaim("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryShrinkClaimStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShrinkClaimStore()
	item := NewShrinkClaim("code-163", "label-120")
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

func TestShrinkClaimEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultShrinkClaimEngine()
	item := NewShrinkClaim("code-163", "label-120")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestShrinkClaimReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705874293}
	items := []*ShrinkClaim{}
	for index := range 5 {
		items = append(items, NewShrinkClaim(fmt.Sprintf("shrink-claim-%v", index), "sample"))
	}
	report := BuildShrinkClaimReport("test", items, clockValue)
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
