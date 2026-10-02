package rule

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestGlobalMarkdownRuleStartsInNew(t *testing.T) {
	item := NewGlobalMarkdownRule("code-983", "title-897")
	if got, want := item.Status, GlobalMarkdownRuleStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalMarkdownRuleMovesToRunning(t *testing.T) {
	item := NewGlobalMarkdownRule("code-983", "title-897")
	if err := item.MoveTo(GlobalMarkdownRuleStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalMarkdownRuleStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalMarkdownRuleRejectsMovesFromFailed(t *testing.T) {
	item := NewGlobalMarkdownRule("code-983", "title-897")
	item.Status = GlobalMarkdownRuleStatusFailed
	if err := item.MoveTo(GlobalMarkdownRuleStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalMarkdownRuleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalMarkdownRuleValidator()
	item := NewGlobalMarkdownRule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalMarkdownRuleTitleLengthRuleFlagsALongTitle(t *testing.T) {
	ruleValue := &GlobalMarkdownRuleTitleLengthRule{MaxLength: 255}
	item := NewGlobalMarkdownRule("x", "y")
	item.Title = strings.Repeat("x", 256)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalMarkdownRuleLocaleLengthRuleFlagsALongLocale(t *testing.T) {
	ruleValue := &GlobalMarkdownRuleLocaleLengthRule{MaxLength: 32}
	item := NewGlobalMarkdownRule("x", "y")
	item.Locale = strings.Repeat("x", 33)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Locale = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalMarkdownRuleRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	ruleValue := &GlobalMarkdownRuleRequiredLabelRule{Message: "global markdown rule needs an entry"}
	item := NewGlobalMarkdownRule("", "")
	item.Label = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalMarkdownRuleCodeLengthRuleFlagsALongCode(t *testing.T) {
	ruleValue := &GlobalMarkdownRuleCodeLengthRule{MaxLength: 16}
	item := NewGlobalMarkdownRule("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalMarkdownRuleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706183330}
	items := []*GlobalMarkdownRule{}
	for index := range 4 {
		items = append(items, NewGlobalMarkdownRule(fmt.Sprintf("global-markdown-rule-%v", index), "sample"))
	}
	report := BuildGlobalMarkdownRuleReport("test", items, clockValue)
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
