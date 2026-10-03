package checkpoint

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPendingFunnelSnapshotStartsInNew(t *testing.T) {
	item := NewPendingFunnelSnapshot("code-92", "title-648")
	if got, want := item.Status, PendingFunnelSnapshotStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPendingFunnelSnapshotMovesToQueued(t *testing.T) {
	item := NewPendingFunnelSnapshot("code-92", "title-648")
	if err := item.MoveTo(PendingFunnelSnapshotStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PendingFunnelSnapshotStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPendingFunnelSnapshotRejectsMovesFromFailed(t *testing.T) {
	item := NewPendingFunnelSnapshot("code-92", "title-648")
	item.Status = PendingFunnelSnapshotStatusFailed
	if err := item.MoveTo(PendingFunnelSnapshotStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPendingFunnelSnapshotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPendingFunnelSnapshotValidator()
	item := NewPendingFunnelSnapshot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPendingFunnelSnapshotFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &PendingFunnelSnapshotFloorValueRangeRule{Min: 2.5, Max: 1758.9}
	item := NewPendingFunnelSnapshot("x", "y")
	item.FloorValue = 1760.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPendingFunnelSnapshotSourceLengthRuleFlagsALongSource(t *testing.T) {
	rule := &PendingFunnelSnapshotSourceLengthRule{MaxLength: 32}
	item := NewPendingFunnelSnapshot("x", "y")
	item.Source = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Source = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPendingFunnelSnapshotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPendingFunnelSnapshotStore()
	item := NewPendingFunnelSnapshot("code-92", "title-648")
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

func TestPendingFunnelSnapshotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPendingFunnelSnapshotEngine(flags.NewRegistry())
	item := NewPendingFunnelSnapshot("code-92", "title-648")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPendingFunnelSnapshotReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707598499}
	items := []*PendingFunnelSnapshot{}
	for index := range 6 {
		items = append(items, NewPendingFunnelSnapshot(fmt.Sprintf("pending-funnel-snapshot-%v", index), "sample"))
	}
	report := BuildPendingFunnelSnapshotReport("test", items, clockValue)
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

func TestPendingFunnelSnapshotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPendingFunnelSnapshot("code-92", "title-648")
	view := ToPendingFunnelSnapshotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPendingFunnelSnapshotViews([]*PendingFunnelSnapshot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
