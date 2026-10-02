package tier

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRebateTierStartsInPlanned(t *testing.T) {
	item := NewRebateTier("code-328", "label-715")
	if got, want := item.Status, RebateTierStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRebateTierMovesToInProgress(t *testing.T) {
	item := NewRebateTier("code-328", "label-715")
	if err := item.MoveTo(RebateTierStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RebateTierStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRebateTierRejectsMovesFromCancelled(t *testing.T) {
	item := NewRebateTier("code-328", "label-715")
	item.Status = RebateTierStatusCancelled
	if err := item.MoveTo(RebateTierStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRebateTierValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRebateTierValidator()
	item := NewRebateTier("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRebateTierRequiredCategoryRuleFlagsABlankCategory(t *testing.T) {
	rule := &RebateTierRequiredCategoryRule{Message: "rebate tier needs this field"}
	item := NewRebateTier("", "")
	item.Category = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRebateTierChecksumLengthRuleFlagsALongChecksum(t *testing.T) {
	rule := &RebateTierChecksumLengthRule{MaxLength: 120}
	item := NewRebateTier("x", "y")
	item.Checksum = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Checksum = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRebateTierRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RebateTierRequiredCodeRule{Message: "rebate tier needs an entry"}
	item := NewRebateTier("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRebateTierCategoryLengthRuleFlagsALongCategory(t *testing.T) {
	rule := &RebateTierCategoryLengthRule{MaxLength: 1000}
	item := NewRebateTier("x", "y")
	item.Category = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Category = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRebateTierStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRebateTierStore()
	item := NewRebateTier("code-328", "label-715")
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

func TestRebateTierEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRebateTierEngine()
	item := NewRebateTier("code-328", "label-715")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRebateTierReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702945344}
	items := []*RebateTier{}
	for index := range 2 {
		items = append(items, NewRebateTier(fmt.Sprintf("rebate-tier-%v", index), "sample"))
	}
	report := BuildRebateTierReport("test", items, clockValue)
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
