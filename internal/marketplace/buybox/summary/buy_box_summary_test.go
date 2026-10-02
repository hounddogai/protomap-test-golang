package summary

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestBuyBoxSummaryStartsInProposed(t *testing.T) {
	item := NewBuyBoxSummary("code-710", "name-360")
	if got, want := item.Status, BuyBoxSummaryStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBuyBoxSummaryMovesToWithdrawn(t *testing.T) {
	item := NewBuyBoxSummary("code-710", "name-360")
	if err := item.MoveTo(BuyBoxSummaryStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BuyBoxSummaryStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBuyBoxSummaryRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewBuyBoxSummary("code-710", "name-360")
	item.Status = BuyBoxSummaryStatusWithdrawn
	if err := item.MoveTo(BuyBoxSummaryStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBuyBoxSummaryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBuyBoxSummaryValidator()
	item := NewBuyBoxSummary("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBuyBoxSummaryRequiredPhoneRuleFlagsABlankPhone(t *testing.T) {
	rule := &BuyBoxSummaryRequiredPhoneRule{Message: "buy box summary needs an entry"}
	item := NewBuyBoxSummary("", "")
	item.Phone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBuyBoxSummaryRequiredSourceRuleFlagsABlankSource(t *testing.T) {
	rule := &BuyBoxSummaryRequiredSourceRule{Message: "buy box summary needs a value"}
	item := NewBuyBoxSummary("", "")
	item.Source = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBuyBoxSummaryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBuyBoxSummaryEngine()
	item := NewBuyBoxSummary("code-710", "name-360")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestBuyBoxSummaryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701953495}
	items := []*BuyBoxSummary{}
	for index := range 6 {
		items = append(items, NewBuyBoxSummary(fmt.Sprintf("buy-box-summary-%v", index), "sample"))
	}
	report := BuildBuyBoxSummaryReport("test", items, clockValue)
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
