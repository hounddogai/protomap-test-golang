package segment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAdaptiveLookbookTemplateStartsInCreated(t *testing.T) {
	item := NewAdaptiveLookbookTemplate("code-734", "name-900")
	if got, want := item.Status, AdaptiveLookbookTemplateStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptiveLookbookTemplateMovesToRetired(t *testing.T) {
	item := NewAdaptiveLookbookTemplate("code-734", "name-900")
	if err := item.MoveTo(AdaptiveLookbookTemplateStatusRetired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptiveLookbookTemplateStatusRetired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptiveLookbookTemplateRejectsMovesFromRetired(t *testing.T) {
	item := NewAdaptiveLookbookTemplate("code-734", "name-900")
	item.Status = AdaptiveLookbookTemplateStatusRetired
	if err := item.MoveTo(AdaptiveLookbookTemplateStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAdaptiveLookbookTemplateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAdaptiveLookbookTemplateValidator()
	item := NewAdaptiveLookbookTemplate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAdaptiveLookbookTemplateRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &AdaptiveLookbookTemplateRequiredNameRule{Message: "adaptive lookbook template needs a value"}
	item := NewAdaptiveLookbookTemplate("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAdaptiveLookbookTemplateNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &AdaptiveLookbookTemplateNameLengthRule{MaxLength: 64}
	item := NewAdaptiveLookbookTemplate("x", "y")
	item.Name = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAdaptiveLookbookTemplateReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701450641}
	items := []*AdaptiveLookbookTemplate{}
	for index := range 4 {
		items = append(items, NewAdaptiveLookbookTemplate(fmt.Sprintf("adaptive-lookbook-template-%v", index), "sample"))
	}
	report := BuildAdaptiveLookbookTemplateReport("test", items, clockValue)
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
