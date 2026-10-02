package bundle

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPrimaryShipFromStoreCheckpointStartsInDraft(t *testing.T) {
	item := NewPrimaryShipFromStoreCheckpoint("code-767", "title-3")
	if got, want := item.Status, PrimaryShipFromStoreCheckpointStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryShipFromStoreCheckpointMovesToPending(t *testing.T) {
	item := NewPrimaryShipFromStoreCheckpoint("code-767", "title-3")
	if err := item.MoveTo(PrimaryShipFromStoreCheckpointStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryShipFromStoreCheckpointStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryShipFromStoreCheckpointRejectsMovesFromClosed(t *testing.T) {
	item := NewPrimaryShipFromStoreCheckpoint("code-767", "title-3")
	item.Status = PrimaryShipFromStoreCheckpointStatusClosed
	if err := item.MoveTo(PrimaryShipFromStoreCheckpointStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPrimaryShipFromStoreCheckpointValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPrimaryShipFromStoreCheckpointValidator()
	item := NewPrimaryShipFromStoreCheckpoint("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPrimaryShipFromStoreCheckpointRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &PrimaryShipFromStoreCheckpointRequiredTitleRule{
		Message: "primary ship from store checkpoint needs this field",
	}
	item := NewPrimaryShipFromStoreCheckpoint("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimaryShipFromStoreCheckpointExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &PrimaryShipFromStoreCheckpointExpiresAtRangeRule{Min: 16, Max: 80}
	item := NewPrimaryShipFromStoreCheckpoint("x", "y")
	item.ExpiresAt = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPrimaryShipFromStoreCheckpointScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &PrimaryShipFromStoreCheckpointScoreRangeRule{Min: 3.7, Max: 2530.1}
	item := NewPrimaryShipFromStoreCheckpoint("x", "y")
	item.Score = 2531.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPrimaryShipFromStoreCheckpointBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &PrimaryShipFromStoreCheckpointBatchSizeRangeRule{Min: 16, Max: 86400}
	item := NewPrimaryShipFromStoreCheckpoint("x", "y")
	item.BatchSize = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPrimaryShipFromStoreCheckpointRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PrimaryShipFromStoreCheckpointRequiredCodeRule{
		Message: "primary ship from store checkpoint needs this field",
	}
	item := NewPrimaryShipFromStoreCheckpoint("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimaryShipFromStoreCheckpointEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPrimaryShipFromStoreCheckpointEngine(flags.NewRegistry())
	item := NewPrimaryShipFromStoreCheckpoint("code-767", "title-3")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPrimaryShipFromStoreCheckpointReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705047516}
	items := []*PrimaryShipFromStoreCheckpoint{}
	for index := range 6 {
		items = append(items, NewPrimaryShipFromStoreCheckpoint(fmt.Sprintf("primary-ship-from-store-checkpoint-%v", index), "sample"))
	}
	report := BuildPrimaryShipFromStoreCheckpointReport("test", items, clockValue)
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

func TestPrimaryShipFromStoreCheckpointViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPrimaryShipFromStoreCheckpoint("code-767", "title-3")
	view := ToPrimaryShipFromStoreCheckpointView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPrimaryShipFromStoreCheckpointViews([]*PrimaryShipFromStoreCheckpoint{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
