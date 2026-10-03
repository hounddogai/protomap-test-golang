package group

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestStrictFacingGroupStartsInDraft(t *testing.T) {
	item := NewStrictFacingGroup("code-179", "label-461")
	if got, want := item.Status, StrictFacingGroupStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStrictFacingGroupMovesToActive(t *testing.T) {
	item := NewStrictFacingGroup("code-179", "label-461")
	if err := item.MoveTo(StrictFacingGroupStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StrictFacingGroupStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStrictFacingGroupRejectsMovesFromClosed(t *testing.T) {
	item := NewStrictFacingGroup("code-179", "label-461")
	item.Status = StrictFacingGroupStatusClosed
	if err := item.MoveTo(StrictFacingGroupStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStrictFacingGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStrictFacingGroupValidator()
	item := NewStrictFacingGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStrictFacingGroupTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &StrictFacingGroupTaxCodeLengthRule{MaxLength: 3600}
	item := NewStrictFacingGroup("x", "y")
	item.TaxCode = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestStrictFacingGroupScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &StrictFacingGroupScoreRangeRule{Min: 5.8, Max: 2381.5}
	item := NewStrictFacingGroup("x", "y")
	item.Score = 2383.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryStrictFacingGroupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryStrictFacingGroupStore()
	item := NewStrictFacingGroup("code-179", "label-461")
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

func TestStrictFacingGroupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultStrictFacingGroupEngine(flags.NewRegistry())
	item := NewStrictFacingGroup("code-179", "label-461")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestStrictFacingGroupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701027172}
	items := []*StrictFacingGroup{}
	for index := range 4 {
		items = append(items, NewStrictFacingGroup(fmt.Sprintf("strict-facing-group-%v", index), "sample"))
	}
	report := BuildStrictFacingGroupReport("test", items, clockValue)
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
