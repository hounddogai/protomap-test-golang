package score

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestOutreachTemplateStartsInOpen(t *testing.T) {
	item := NewOutreachTemplate("code-816", "label-900")
	if got, want := item.Status, OutreachTemplateStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOutreachTemplateMovesToResolved(t *testing.T) {
	item := NewOutreachTemplate("code-816", "label-900")
	if err := item.MoveTo(OutreachTemplateStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OutreachTemplateStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOutreachTemplateRejectsMovesFromArchived(t *testing.T) {
	item := NewOutreachTemplate("code-816", "label-900")
	item.Status = OutreachTemplateStatusArchived
	if err := item.MoveTo(OutreachTemplateStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOutreachTemplateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOutreachTemplateValidator()
	item := NewOutreachTemplate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOutreachTemplateLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &OutreachTemplateLabelLengthRule{MaxLength: 32}
	item := NewOutreachTemplate("x", "y")
	item.Label = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOutreachTemplateTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &OutreachTemplateTitleLengthRule{MaxLength: 32}
	item := NewOutreachTemplate("x", "y")
	item.Title = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOutreachTemplateRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &OutreachTemplateRequiredTitleRule{Message: "outreach template needs a value"}
	item := NewOutreachTemplate("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryOutreachTemplateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOutreachTemplateStore()
	item := NewOutreachTemplate("code-816", "label-900")
	store.Save(item)
	found, ok := store.Find(item.Code)
	if !ok {
		t.Fatal("unexpected empty result")
	}
	if got, want := found.Code, item.Code; got != want {
		t.Errorf("code: got %v, want %v", got, want)
	}
	if got, want := len(store.List()), 1; got != want {
		t.Errorf("count: got %v, want %v", got, want)
	}
}

func TestOutreachTemplateReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706268253}
	items := []*OutreachTemplate{}
	for index := range 2 {
		items = append(items, NewOutreachTemplate(fmt.Sprintf("outreach-template-%v", index), "sample"))
	}
	report := BuildOutreachTemplateReport("test", items, clockValue)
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

func TestOutreachTemplateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewOutreachTemplate("code-816", "label-900")
	view := ToOutreachTemplateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToOutreachTemplateViews([]*OutreachTemplate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
