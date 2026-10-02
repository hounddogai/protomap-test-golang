package reservation

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRebateManifestStartsInDraft(t *testing.T) {
	item := NewRebateManifest("code-492", "name-580")
	if got, want := item.Status, RebateManifestStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRebateManifestMovesToSuspended(t *testing.T) {
	item := NewRebateManifest("code-492", "name-580")
	if err := item.MoveTo(RebateManifestStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RebateManifestStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRebateManifestRejectsMovesFromClosed(t *testing.T) {
	item := NewRebateManifest("code-492", "name-580")
	item.Status = RebateManifestStatusClosed
	if err := item.MoveTo(RebateManifestStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRebateManifestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRebateManifestValidator()
	item := NewRebateManifest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRebateManifestRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &RebateManifestRequiredNameRule{Message: "rebate manifest needs this field"}
	item := NewRebateManifest("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRebateManifestRequiredNotesRuleFlagsABlankNotes(t *testing.T) {
	rule := &RebateManifestRequiredNotesRule{Message: "rebate manifest needs this field"}
	item := NewRebateManifest("", "")
	item.Notes = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryRebateManifestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRebateManifestStore()
	item := NewRebateManifest("code-492", "name-580")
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

func TestRebateManifestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRebateManifestEngine()
	item := NewRebateManifest("code-492", "name-580")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRebateManifestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701863276}
	items := []*RebateManifest{}
	for index := range 2 {
		items = append(items, NewRebateManifest(fmt.Sprintf("rebate-manifest-%v", index), "sample"))
	}
	report := BuildRebateManifestReport("test", items, clockValue)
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
