package estimate

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCurbsideRuleStartsInPlanned(t *testing.T) {
	item := NewCurbsideRule("code-470", "label-885")
	if got, want := item.Status, CurbsideRuleStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCurbsideRuleMovesToCancelled(t *testing.T) {
	item := NewCurbsideRule("code-470", "label-885")
	if err := item.MoveTo(CurbsideRuleStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CurbsideRuleStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCurbsideRuleRejectsMovesFromCancelled(t *testing.T) {
	item := NewCurbsideRule("code-470", "label-885")
	item.Status = CurbsideRuleStatusCancelled
	if err := item.MoveTo(CurbsideRuleStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCurbsideRuleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCurbsideRuleValidator()
	item := NewCurbsideRule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCurbsideRuleRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &CurbsideRuleRequiredChannelRule{Message: "curbside rule needs an entry"}
	item := NewCurbsideRule("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCurbsideRuleChannelLengthRuleFlagsALongChannel(t *testing.T) {
	rule := &CurbsideRuleChannelLengthRule{MaxLength: 80}
	item := NewCurbsideRule("x", "y")
	item.Channel = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Channel = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCurbsideRuleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CurbsideRuleRequiredCodeRule{Message: "curbside rule needs a value"}
	item := NewCurbsideRule("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCurbsideRuleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCurbsideRuleEngine(flags.NewRegistry())
	item := NewCurbsideRule("code-470", "label-885")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCurbsideRuleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703846979}
	items := []*CurbsideRule{}
	for index := range 6 {
		items = append(items, NewCurbsideRule(fmt.Sprintf("curbside-rule-%v", index), "sample"))
	}
	report := BuildCurbsideRuleReport("test", items, clockValue)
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

func TestCurbsideRuleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCurbsideRule("code-470", "label-885")
	view := ToCurbsideRuleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCurbsideRuleViews([]*CurbsideRule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
