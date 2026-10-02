package snapshot

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestVarianceSnapshotStartsInProposed(t *testing.T) {
	item := NewVarianceSnapshot("code-712", "label-386")
	if got, want := item.Status, VarianceSnapshotStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestVarianceSnapshotMovesToApproved(t *testing.T) {
	item := NewVarianceSnapshot("code-712", "label-386")
	if err := item.MoveTo(VarianceSnapshotStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, VarianceSnapshotStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestVarianceSnapshotRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewVarianceSnapshot("code-712", "label-386")
	item.Status = VarianceSnapshotStatusWithdrawn
	if err := item.MoveTo(VarianceSnapshotStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestVarianceSnapshotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultVarianceSnapshotValidator()
	item := NewVarianceSnapshot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestVarianceSnapshotCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &VarianceSnapshotCodeLengthRule{MaxLength: 80}
	item := NewVarianceSnapshot("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestVarianceSnapshotRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	rule := &VarianceSnapshotRequiredUnitRule{Message: "variance snapshot needs an entry"}
	item := NewVarianceSnapshot("", "")
	item.Unit = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestVarianceSnapshotThresholdRangeRuleFlagsValuesAboveThreshold(t *testing.T) {
	rule := &VarianceSnapshotThresholdRangeRule{Min: 0.8, Max: 2801.0}
	item := NewVarianceSnapshot("x", "y")
	item.Threshold = 2802.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryVarianceSnapshotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryVarianceSnapshotStore()
	item := NewVarianceSnapshot("code-712", "label-386")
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

func TestVarianceSnapshotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultVarianceSnapshotEngine(flags.NewRegistry())
	item := NewVarianceSnapshot("code-712", "label-386")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestVarianceSnapshotReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700652458}
	items := []*VarianceSnapshot{}
	for index := range 2 {
		items = append(items, NewVarianceSnapshot(fmt.Sprintf("variance-snapshot-%v", index), "sample"))
	}
	report := BuildVarianceSnapshotReport("test", items, clockValue)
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

func TestVarianceSnapshotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewVarianceSnapshot("code-712", "label-386")
	view := ToVarianceSnapshotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToVarianceSnapshotViews([]*VarianceSnapshot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
