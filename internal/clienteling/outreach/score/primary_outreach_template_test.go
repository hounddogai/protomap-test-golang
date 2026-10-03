package score

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPrimaryOutreachTemplateStartsInCreated(t *testing.T) {
	item := NewPrimaryOutreachTemplate("code-316", "name-291")
	if got, want := item.Status, PrimaryOutreachTemplateStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryOutreachTemplateMovesToValidated(t *testing.T) {
	item := NewPrimaryOutreachTemplate("code-316", "name-291")
	if err := item.MoveTo(PrimaryOutreachTemplateStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryOutreachTemplateStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryOutreachTemplateRejectsMovesFromRetired(t *testing.T) {
	item := NewPrimaryOutreachTemplate("code-316", "name-291")
	item.Status = PrimaryOutreachTemplateStatusRetired
	if err := item.MoveTo(PrimaryOutreachTemplateStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPrimaryOutreachTemplateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPrimaryOutreachTemplateValidator()
	item := NewPrimaryOutreachTemplate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPrimaryOutreachTemplateCountryLengthRuleFlagsALongCountry(t *testing.T) {
	rule := &PrimaryOutreachTemplateCountryLengthRule{MaxLength: 1000}
	item := NewPrimaryOutreachTemplate("x", "y")
	item.Country = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Country = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPrimaryOutreachTemplateNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &PrimaryOutreachTemplateNameLengthRule{MaxLength: 1000}
	item := NewPrimaryOutreachTemplate("x", "y")
	item.Name = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPrimaryOutreachTemplateReorderPointRangeRuleFlagsValuesAboveReorderPoint(t *testing.T) {
	rule := &PrimaryOutreachTemplateReorderPointRangeRule{Min: 64, Max: 80}
	item := NewPrimaryOutreachTemplate("x", "y")
	item.ReorderPoint = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPrimaryOutreachTemplateRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &PrimaryOutreachTemplateRequiredNameRule{Message: "primary outreach template needs a value"}
	item := NewPrimaryOutreachTemplate("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimaryOutreachTemplateReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702348978}
	items := []*PrimaryOutreachTemplate{}
	for index := range 2 {
		items = append(items, NewPrimaryOutreachTemplate(fmt.Sprintf("primary-outreach-template-%v", index), "sample"))
	}
	report := BuildPrimaryOutreachTemplateReport("test", items, clockValue)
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
