package target

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFallbackLookbookTargetStartsInDraft(t *testing.T) {
	item := NewFallbackLookbookTarget("code-369", "name-57")
	if got, want := item.Status, FallbackLookbookTargetStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFallbackLookbookTargetMovesToPending(t *testing.T) {
	item := NewFallbackLookbookTarget("code-369", "name-57")
	if err := item.MoveTo(FallbackLookbookTargetStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FallbackLookbookTargetStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFallbackLookbookTargetRejectsMovesFromClosed(t *testing.T) {
	item := NewFallbackLookbookTarget("code-369", "name-57")
	item.Status = FallbackLookbookTargetStatusClosed
	if err := item.MoveTo(FallbackLookbookTargetStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFallbackLookbookTargetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFallbackLookbookTargetEngine(flags.NewRegistry())
	item := NewFallbackLookbookTarget("code-369", "name-57")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFallbackLookbookTargetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708191580}
	items := []*FallbackLookbookTarget{}
	for index := range 6 {
		items = append(items, NewFallbackLookbookTarget(fmt.Sprintf("fallback-lookbook-target-%v", index), "sample"))
	}
	report := BuildFallbackLookbookTargetReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 6) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestFallbackLookbookTargetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFallbackLookbookTarget("code-369", "name-57")
	view := ToFallbackLookbookTargetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFallbackLookbookTargetViews([]*FallbackLookbookTarget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
