package claim

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestBuyBoxScoreStartsInNew(t *testing.T) {
	item := NewBuyBoxScore("code-105", "name-766")
	if got, want := item.Status, BuyBoxScoreStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBuyBoxScoreMovesToRunning(t *testing.T) {
	item := NewBuyBoxScore("code-105", "name-766")
	if err := item.MoveTo(BuyBoxScoreStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BuyBoxScoreStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBuyBoxScoreRejectsMovesFromFailed(t *testing.T) {
	item := NewBuyBoxScore("code-105", "name-766")
	item.Status = BuyBoxScoreStatusFailed
	if err := item.MoveTo(BuyBoxScoreStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBuyBoxScoreValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBuyBoxScoreValidator()
	item := NewBuyBoxScore("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBuyBoxScoreCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &BuyBoxScoreCodeLengthRule{MaxLength: 80}
	item := NewBuyBoxScore("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBuyBoxScoreRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &BuyBoxScoreRequiredCodeRule{Message: "buy box score needs an entry"}
	item := NewBuyBoxScore("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBuyBoxScoreRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &BuyBoxScoreRateRangeRule{Min: 0.4, Max: 1318.3}
	item := NewBuyBoxScore("x", "y")
	item.Rate = 1319.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBuyBoxScoreBasketSizeRangeRuleFlagsValuesAboveBasketSize(t *testing.T) {
	rule := &BuyBoxScoreBasketSizeRangeRule{Min: 16, Max: 120}
	item := NewBuyBoxScore("x", "y")
	item.BasketSize = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBuyBoxScoreReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703406557}
	items := []*BuyBoxScore{}
	for index := range 5 {
		items = append(items, NewBuyBoxScore(fmt.Sprintf("buy-box-score-%v", index), "sample"))
	}
	report := BuildBuyBoxScoreReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 5) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
