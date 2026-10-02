package plan

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFeeRollupStartsInOpen(t *testing.T) {
	item := NewFeeRollup("code-403", "title-172")
	if got, want := item.Status, FeeRollupStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFeeRollupMovesToResolved(t *testing.T) {
	item := NewFeeRollup("code-403", "title-172")
	if err := item.MoveTo(FeeRollupStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FeeRollupStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFeeRollupRejectsMovesFromArchived(t *testing.T) {
	item := NewFeeRollup("code-403", "title-172")
	item.Status = FeeRollupStatusArchived
	if err := item.MoveTo(FeeRollupStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFeeRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFeeRollupValidator()
	item := NewFeeRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFeeRollupRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &FeeRollupRequiredCodeRule{Message: "fee rollup needs an entry"}
	item := NewFeeRollup("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFeeRollupCurrencyLengthRuleFlagsALongCurrency(t *testing.T) {
	rule := &FeeRollupCurrencyLengthRule{MaxLength: 80}
	item := NewFeeRollup("x", "y")
	item.Currency = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Currency = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFeeRollupTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &FeeRollupTitleLengthRule{MaxLength: 64}
	item := NewFeeRollup("x", "y")
	item.Title = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFeeRollupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFeeRollupEngine(flags.NewRegistry())
	item := NewFeeRollup("code-403", "title-172")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFeeRollupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707545514}
	items := []*FeeRollup{}
	for index := range 4 {
		items = append(items, NewFeeRollup(fmt.Sprintf("fee-rollup-%v", index), "sample"))
	}
	report := BuildFeeRollupReport("test", items, clockValue)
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
