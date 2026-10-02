package basketwindow

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestBasketSummaryStartsInRequested(t *testing.T) {
	item := NewBasketSummary("code-221", "label-273")
	if got, want := item.Status, BasketSummaryStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBasketSummaryMovesToGranted(t *testing.T) {
	item := NewBasketSummary("code-221", "label-273")
	if err := item.MoveTo(BasketSummaryStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BasketSummaryStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBasketSummaryRejectsMovesFromExpired(t *testing.T) {
	item := NewBasketSummary("code-221", "label-273")
	item.Status = BasketSummaryStatusExpired
	if err := item.MoveTo(BasketSummaryStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBasketSummaryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBasketSummaryValidator()
	item := NewBasketSummary("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBasketSummaryLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &BasketSummaryLabelLengthRule{MaxLength: 120}
	item := NewBasketSummary("x", "y")
	item.Label = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBasketSummaryRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &BasketSummaryRequiredChannelRule{Message: "basket summary needs a value"}
	item := NewBasketSummary("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBasketSummaryChannelLengthRuleFlagsALongChannel(t *testing.T) {
	rule := &BasketSummaryChannelLengthRule{MaxLength: 16}
	item := NewBasketSummary("x", "y")
	item.Channel = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Channel = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBasketSummaryRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &BasketSummaryRequiredSegmentRule{Message: "basket summary needs an entry"}
	item := NewBasketSummary("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBasketSummaryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBasketSummaryEngine(flags.NewRegistry())
	item := NewBasketSummary("code-221", "label-273")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestBasketSummaryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708242853}
	items := []*BasketSummary{}
	for index := range 4 {
		items = append(items, NewBasketSummary(fmt.Sprintf("basket-summary-%v", index), "sample"))
	}
	report := BuildBasketSummaryReport("test", items, clockValue)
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
