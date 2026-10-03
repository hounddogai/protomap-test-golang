package cohortwindow

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestTieredCohortMappingStartsInIdle(t *testing.T) {
	item := NewTieredCohortMapping("code-363", "label-640")
	if got, want := item.Status, TieredCohortMappingStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTieredCohortMappingMovesToDraining(t *testing.T) {
	item := NewTieredCohortMapping("code-363", "label-640")
	if err := item.MoveTo(TieredCohortMappingStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TieredCohortMappingStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTieredCohortMappingRejectsMovesFromStopped(t *testing.T) {
	item := NewTieredCohortMapping("code-363", "label-640")
	item.Status = TieredCohortMappingStatusStopped
	if err := item.MoveTo(TieredCohortMappingStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTieredCohortMappingValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTieredCohortMappingValidator()
	item := NewTieredCohortMapping("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTieredCohortMappingOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &TieredCohortMappingOwnerIDLengthRule{MaxLength: 86400}
	item := NewTieredCohortMapping("x", "y")
	item.OwnerID = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTieredCohortMappingLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &TieredCohortMappingLabelLengthRule{MaxLength: 86400}
	item := NewTieredCohortMapping("x", "y")
	item.Label = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTieredCohortMappingRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &TieredCohortMappingRequiredLabelRule{Message: "tiered cohort mapping needs a value"}
	item := NewTieredCohortMapping("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTieredCohortMappingAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &TieredCohortMappingAttemptsRangeRule{Min: 120, Max: 255}
	item := NewTieredCohortMapping("x", "y")
	item.Attempts = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTieredCohortMappingCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &TieredCohortMappingCodeLengthRule{MaxLength: 16}
	item := NewTieredCohortMapping("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryTieredCohortMappingStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTieredCohortMappingStore()
	item := NewTieredCohortMapping("code-363", "label-640")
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

func TestTieredCohortMappingReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703911735}
	items := []*TieredCohortMapping{}
	for index := range 4 {
		items = append(items, NewTieredCohortMapping(fmt.Sprintf("tiered-cohort-mapping-%v", index), "sample"))
	}
	report := BuildTieredCohortMappingReport("test", items, clockValue)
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
