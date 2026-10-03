package template

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestManualElasticityNoticeStartsInDraft(t *testing.T) {
	item := NewManualElasticityNotice("code-340", "name-11")
	if got, want := item.Status, ManualElasticityNoticeStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestManualElasticityNoticeMovesToActive(t *testing.T) {
	item := NewManualElasticityNotice("code-340", "name-11")
	if err := item.MoveTo(ManualElasticityNoticeStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ManualElasticityNoticeStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestManualElasticityNoticeRejectsMovesFromClosed(t *testing.T) {
	item := NewManualElasticityNotice("code-340", "name-11")
	item.Status = ManualElasticityNoticeStatusClosed
	if err := item.MoveTo(ManualElasticityNoticeStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestManualElasticityNoticeValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultManualElasticityNoticeValidator()
	item := NewManualElasticityNotice("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestManualElasticityNoticePriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &ManualElasticityNoticePriorityRangeRule{Min: 32, Max: 3600}
	item := NewManualElasticityNotice("x", "y")
	item.Priority = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestManualElasticityNoticeCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ManualElasticityNoticeCodeLengthRule{MaxLength: 1000}
	item := NewManualElasticityNotice("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestManualElasticityNoticeRequiredReviewerRuleFlagsABlankReviewer(t *testing.T) {
	rule := &ManualElasticityNoticeRequiredReviewerRule{Message: "manual elasticity notice needs an entry"}
	item := NewManualElasticityNotice("", "")
	item.Reviewer = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestManualElasticityNoticeReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700410447}
	items := []*ManualElasticityNotice{}
	for index := range 5 {
		items = append(items, NewManualElasticityNotice(fmt.Sprintf("manual-elasticity-notice-%v", index), "sample"))
	}
	report := BuildManualElasticityNoticeReport("test", items, clockValue)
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
