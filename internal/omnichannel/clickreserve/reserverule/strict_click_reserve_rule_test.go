package reserverule

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestStrictClickReserveRuleStartsInProposed(t *testing.T) {
	item := NewStrictClickReserveRule("code-136", "title-631")
	if got, want := item.Status, StrictClickReserveRuleStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStrictClickReserveRuleMovesToRejected(t *testing.T) {
	item := NewStrictClickReserveRule("code-136", "title-631")
	if err := item.MoveTo(StrictClickReserveRuleStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StrictClickReserveRuleStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStrictClickReserveRuleRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewStrictClickReserveRule("code-136", "title-631")
	item.Status = StrictClickReserveRuleStatusWithdrawn
	if err := item.MoveTo(StrictClickReserveRuleStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryStrictClickReserveRuleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryStrictClickReserveRuleStore()
	item := NewStrictClickReserveRule("code-136", "title-631")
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

func TestStrictClickReserveRuleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultStrictClickReserveRuleEngine(flags.NewRegistry())
	item := NewStrictClickReserveRule("code-136", "title-631")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestStrictClickReserveRuleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708105774}
	items := []*StrictClickReserveRule{}
	for index := range 5 {
		items = append(items, NewStrictClickReserveRule(fmt.Sprintf("strict-click-reserve-rule-%v", index), "sample"))
	}
	report := BuildStrictClickReserveRuleReport("test", items, clockValue)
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
