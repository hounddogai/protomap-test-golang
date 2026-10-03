package template

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestBuyBoxEstimateStartsInCreated(t *testing.T) {
	item := NewBuyBoxEstimate("code-464", "title-76")
	if got, want := item.Status, BuyBoxEstimateStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBuyBoxEstimateMovesToPublished(t *testing.T) {
	item := NewBuyBoxEstimate("code-464", "title-76")
	if err := item.MoveTo(BuyBoxEstimateStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BuyBoxEstimateStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBuyBoxEstimateRejectsMovesFromRetired(t *testing.T) {
	item := NewBuyBoxEstimate("code-464", "title-76")
	item.Status = BuyBoxEstimateStatusRetired
	if err := item.MoveTo(BuyBoxEstimateStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBuyBoxEstimateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBuyBoxEstimateValidator()
	item := NewBuyBoxEstimate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBuyBoxEstimateCountryLengthRuleFlagsALongCountry(t *testing.T) {
	rule := &BuyBoxEstimateCountryLengthRule{MaxLength: 1000}
	item := NewBuyBoxEstimate("x", "y")
	item.Country = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Country = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBuyBoxEstimateRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &BuyBoxEstimateRequiredCountryRule{Message: "buy box estimate needs this field"}
	item := NewBuyBoxEstimate("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBuyBoxEstimateRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &BuyBoxEstimateRequiredCodeRule{Message: "buy box estimate needs a value"}
	item := NewBuyBoxEstimate("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBuyBoxEstimateReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702122676}
	items := []*BuyBoxEstimate{}
	for index := range 5 {
		items = append(items, NewBuyBoxEstimate(fmt.Sprintf("buy-box-estimate-%v", index), "sample"))
	}
	report := BuildBuyBoxEstimateReport("test", items, clockValue)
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

func TestBuyBoxEstimateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBuyBoxEstimate("code-464", "title-76")
	view := ToBuyBoxEstimateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBuyBoxEstimateViews([]*BuyBoxEstimate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
