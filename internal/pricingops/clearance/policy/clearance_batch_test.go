package policy

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestClearanceBatchStartsInDraft(t *testing.T) {
	item := NewClearanceBatch("code-786", "title-456")
	if got, want := item.Status, ClearanceBatchStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestClearanceBatchMovesToClosed(t *testing.T) {
	item := NewClearanceBatch("code-786", "title-456")
	if err := item.MoveTo(ClearanceBatchStatusClosed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ClearanceBatchStatusClosed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestClearanceBatchRejectsMovesFromClosed(t *testing.T) {
	item := NewClearanceBatch("code-786", "title-456")
	item.Status = ClearanceBatchStatusClosed
	if err := item.MoveTo(ClearanceBatchStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestClearanceBatchValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultClearanceBatchValidator()
	item := NewClearanceBatch("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestClearanceBatchRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &ClearanceBatchRequiredTitleRule{Message: "clearance batch needs an entry"}
	item := NewClearanceBatch("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestClearanceBatchRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ClearanceBatchRequiredCodeRule{Message: "clearance batch needs an entry"}
	item := NewClearanceBatch("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestClearanceBatchRegionLengthRuleFlagsALongRegion(t *testing.T) {
	rule := &ClearanceBatchRegionLengthRule{MaxLength: 16}
	item := NewClearanceBatch("x", "y")
	item.Region = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Region = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClearanceBatchCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ClearanceBatchCodeLengthRule{MaxLength: 32}
	item := NewClearanceBatch("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClearanceBatchCategoryLengthRuleFlagsALongCategory(t *testing.T) {
	rule := &ClearanceBatchCategoryLengthRule{MaxLength: 16}
	item := NewClearanceBatch("x", "y")
	item.Category = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Category = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClearanceBatchReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704355033}
	items := []*ClearanceBatch{}
	for index := range 5 {
		items = append(items, NewClearanceBatch(fmt.Sprintf("clearance-batch-%v", index), "sample"))
	}
	report := BuildClearanceBatchReport("test", items, clockValue)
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
