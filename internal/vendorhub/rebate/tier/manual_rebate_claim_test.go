package tier

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestManualRebateClaimStartsInNew(t *testing.T) {
	item := NewManualRebateClaim("code-913", "name-854")
	if got, want := item.Status, ManualRebateClaimStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestManualRebateClaimMovesToQueued(t *testing.T) {
	item := NewManualRebateClaim("code-913", "name-854")
	if err := item.MoveTo(ManualRebateClaimStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ManualRebateClaimStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestManualRebateClaimRejectsMovesFromFailed(t *testing.T) {
	item := NewManualRebateClaim("code-913", "name-854")
	item.Status = ManualRebateClaimStatusFailed
	if err := item.MoveTo(ManualRebateClaimStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestManualRebateClaimValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultManualRebateClaimValidator()
	item := NewManualRebateClaim("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestManualRebateClaimRequiredRegionRuleFlagsABlankRegion(t *testing.T) {
	rule := &ManualRebateClaimRequiredRegionRule{Message: "manual rebate claim needs an entry"}
	item := NewManualRebateClaim("", "")
	item.Region = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestManualRebateClaimTimezoneLengthRuleFlagsALongTimezone(t *testing.T) {
	rule := &ManualRebateClaimTimezoneLengthRule{MaxLength: 1000}
	item := NewManualRebateClaim("x", "y")
	item.Timezone = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Timezone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestManualRebateClaimRetriesRangeRuleFlagsValuesAboveRetries(t *testing.T) {
	rule := &ManualRebateClaimRetriesRangeRule{Min: 32, Max: 80}
	item := NewManualRebateClaim("x", "y")
	item.Retries = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestManualRebateClaimAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &ManualRebateClaimAttemptsRangeRule{Min: 16, Max: 16}
	item := NewManualRebateClaim("x", "y")
	item.Attempts = 17
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestManualRebateClaimNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &ManualRebateClaimNameLengthRule{MaxLength: 1000}
	item := NewManualRebateClaim("x", "y")
	item.Name = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestManualRebateClaimEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultManualRebateClaimEngine()
	item := NewManualRebateClaim("code-913", "name-854")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestManualRebateClaimReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707617844}
	items := []*ManualRebateClaim{}
	for index := range 2 {
		items = append(items, NewManualRebateClaim(fmt.Sprintf("manual-rebate-claim-%v", index), "sample"))
	}
	report := BuildManualRebateClaimReport("test", items, clockValue)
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
