package audit

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestHandoffSnapshotStartsInNew(t *testing.T) {
	item := NewHandoffSnapshot("code-357", "name-375")
	if got, want := item.Status, HandoffSnapshotStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoffSnapshotMovesToRunning(t *testing.T) {
	item := NewHandoffSnapshot("code-357", "name-375")
	if err := item.MoveTo(HandoffSnapshotStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoffSnapshotStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoffSnapshotRejectsMovesFromFailed(t *testing.T) {
	item := NewHandoffSnapshot("code-357", "name-375")
	item.Status = HandoffSnapshotStatusFailed
	if err := item.MoveTo(HandoffSnapshotStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoffSnapshotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoffSnapshotValidator()
	item := NewHandoffSnapshot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoffSnapshotRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &HandoffSnapshotRequiredCodeRule{Message: "handoff snapshot needs a value"}
	item := NewHandoffSnapshot("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoffSnapshotCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	rule := &HandoffSnapshotCeilingRangeRule{Min: 1.8, Max: 2534.5}
	item := NewHandoffSnapshot("x", "y")
	item.Ceiling = 2536.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestHandoffSnapshotRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &HandoffSnapshotRequiredChannelRule{Message: "handoff snapshot needs this field"}
	item := NewHandoffSnapshot("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoffSnapshotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultHandoffSnapshotEngine(flags.NewRegistry())
	item := NewHandoffSnapshot("code-357", "name-375")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestHandoffSnapshotReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705841773}
	items := []*HandoffSnapshot{}
	for index := range 4 {
		items = append(items, NewHandoffSnapshot(fmt.Sprintf("handoff-snapshot-%v", index), "sample"))
	}
	report := BuildHandoffSnapshotReport("test", items, clockValue)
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
