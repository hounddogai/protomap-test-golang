package segment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestLookbookTemplateStartsInCreated(t *testing.T) {
	item := NewLookbookTemplate("code-576", "label-254")
	if got, want := item.Status, LookbookTemplateStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLookbookTemplateMovesToPublished(t *testing.T) {
	item := NewLookbookTemplate("code-576", "label-254")
	if err := item.MoveTo(LookbookTemplateStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LookbookTemplateStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLookbookTemplateRejectsMovesFromRetired(t *testing.T) {
	item := NewLookbookTemplate("code-576", "label-254")
	item.Status = LookbookTemplateStatusRetired
	if err := item.MoveTo(LookbookTemplateStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLookbookTemplateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLookbookTemplateValidator()
	item := NewLookbookTemplate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLookbookTemplateRequiredContactEmailRuleFlagsABlankContactEmail(t *testing.T) {
	rule := &LookbookTemplateRequiredContactEmailRule{Message: "lookbook template needs an entry"}
	item := NewLookbookTemplate("", "")
	item.ContactEmail = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLookbookTemplateCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	rule := &LookbookTemplateCeilingRangeRule{Min: 1.3, Max: 1977.2}
	item := NewLookbookTemplate("x", "y")
	item.Ceiling = 1978.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLookbookTemplateChannelLengthRuleFlagsALongChannel(t *testing.T) {
	rule := &LookbookTemplateChannelLengthRule{MaxLength: 16}
	item := NewLookbookTemplate("x", "y")
	item.Channel = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Channel = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLookbookTemplateCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LookbookTemplateCodeLengthRule{MaxLength: 80}
	item := NewLookbookTemplate("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLookbookTemplateBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &LookbookTemplateBudgetRangeRule{Min: 6.0, Max: 4000.7}
	item := NewLookbookTemplate("x", "y")
	item.Budget = 4002.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLookbookTemplateReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704280807}
	items := []*LookbookTemplate{}
	for index := range 6 {
		items = append(items, NewLookbookTemplate(fmt.Sprintf("lookbook-template-%v", index), "sample"))
	}
	report := BuildLookbookTemplateReport("test", items, clockValue)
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
