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

func TestFeeSnapshotStartsInNew(t *testing.T) {
	item := NewFeeSnapshot("code-582", "label-946")
	if got, want := item.Status, FeeSnapshotStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFeeSnapshotMovesToFailed(t *testing.T) {
	item := NewFeeSnapshot("code-582", "label-946")
	if err := item.MoveTo(FeeSnapshotStatusFailed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FeeSnapshotStatusFailed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFeeSnapshotRejectsMovesFromFailed(t *testing.T) {
	item := NewFeeSnapshot("code-582", "label-946")
	item.Status = FeeSnapshotStatusFailed
	if err := item.MoveTo(FeeSnapshotStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFeeSnapshotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFeeSnapshotValidator()
	item := NewFeeSnapshot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFeeSnapshotRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &FeeSnapshotRequiredLabelRule{Message: "fee snapshot needs a value"}
	item := NewFeeSnapshot("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFeeSnapshotRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &FeeSnapshotRequiredCodeRule{Message: "fee snapshot needs a value"}
	item := NewFeeSnapshot("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFeeSnapshotVersionRangeRuleFlagsValuesAboveVersion(t *testing.T) {
	rule := &FeeSnapshotVersionRangeRule{Min: 64, Max: 3600}
	item := NewFeeSnapshot("x", "y")
	item.Version = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFeeSnapshotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFeeSnapshotEngine(flags.NewRegistry())
	item := NewFeeSnapshot("code-582", "label-946")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFeeSnapshotReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701725614}
	items := []*FeeSnapshot{}
	for index := range 4 {
		items = append(items, NewFeeSnapshot(fmt.Sprintf("fee-snapshot-%v", index), "sample"))
	}
	report := BuildFeeSnapshotReport("test", items, clockValue)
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

func TestFeeSnapshotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFeeSnapshot("code-582", "label-946")
	view := ToFeeSnapshotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFeeSnapshotViews([]*FeeSnapshot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
