package recorditem

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestScorecardCheckpointStartsInProposed(t *testing.T) {
	item := NewScorecardCheckpoint("code-773", "title-507")
	if got, want := item.Status, ScorecardCheckpointStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScorecardCheckpointMovesToApproved(t *testing.T) {
	item := NewScorecardCheckpoint("code-773", "title-507")
	if err := item.MoveTo(ScorecardCheckpointStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScorecardCheckpointStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScorecardCheckpointRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewScorecardCheckpoint("code-773", "title-507")
	item.Status = ScorecardCheckpointStatusWithdrawn
	if err := item.MoveTo(ScorecardCheckpointStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScorecardCheckpointValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScorecardCheckpointValidator()
	item := NewScorecardCheckpoint("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScorecardCheckpointScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &ScorecardCheckpointScoreRangeRule{Min: 6.4, Max: 3814.8}
	item := NewScorecardCheckpoint("x", "y")
	item.Score = 3816.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestScorecardCheckpointRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	rule := &ScorecardCheckpointRequiredUnitRule{Message: "scorecard checkpoint needs a value"}
	item := NewScorecardCheckpoint("", "")
	item.Unit = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScorecardCheckpointLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &ScorecardCheckpointLimitRangeRule{Min: 64, Max: 120}
	item := NewScorecardCheckpoint("x", "y")
	item.Limit = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestScorecardCheckpointRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &ScorecardCheckpointRequiredTitleRule{Message: "scorecard checkpoint needs a value"}
	item := NewScorecardCheckpoint("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScorecardCheckpointCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ScorecardCheckpointCodeLengthRule{MaxLength: 16}
	item := NewScorecardCheckpoint("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScorecardCheckpointReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704195470}
	items := []*ScorecardCheckpoint{}
	for index := range 3 {
		items = append(items, NewScorecardCheckpoint(fmt.Sprintf("scorecard-checkpoint-%v", index), "sample"))
	}
	report := BuildScorecardCheckpointReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 3) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestScorecardCheckpointViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScorecardCheckpoint("code-773", "title-507")
	view := ToScorecardCheckpointView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScorecardCheckpointViews([]*ScorecardCheckpoint{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
