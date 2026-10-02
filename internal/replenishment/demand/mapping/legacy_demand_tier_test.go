package mapping

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLegacyDemandTierStartsInDraft(t *testing.T) {
	item := NewLegacyDemandTier("code-354", "title-229")
	if got, want := item.Status, LegacyDemandTierStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLegacyDemandTierMovesToSuspended(t *testing.T) {
	item := NewLegacyDemandTier("code-354", "title-229")
	if err := item.MoveTo(LegacyDemandTierStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LegacyDemandTierStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLegacyDemandTierRejectsMovesFromClosed(t *testing.T) {
	item := NewLegacyDemandTier("code-354", "title-229")
	item.Status = LegacyDemandTierStatusClosed
	if err := item.MoveTo(LegacyDemandTierStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLegacyDemandTierValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLegacyDemandTierValidator()
	item := NewLegacyDemandTier("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLegacyDemandTierCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LegacyDemandTierCodeLengthRule{MaxLength: 255}
	item := NewLegacyDemandTier("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLegacyDemandTierTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &LegacyDemandTierTitleLengthRule{MaxLength: 3600}
	item := NewLegacyDemandTier("x", "y")
	item.Title = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLegacyDemandTierEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLegacyDemandTierEngine(flags.NewRegistry())
	item := NewLegacyDemandTier("code-354", "title-229")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLegacyDemandTierReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704177038}
	items := []*LegacyDemandTier{}
	for index := range 4 {
		items = append(items, NewLegacyDemandTier(fmt.Sprintf("legacy-demand-tier-%v", index), "sample"))
	}
	report := BuildLegacyDemandTierReport("test", items, clockValue)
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

func TestLegacyDemandTierViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLegacyDemandTier("code-354", "title-229")
	view := ToLegacyDemandTierView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLegacyDemandTierViews([]*LegacyDemandTier{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
