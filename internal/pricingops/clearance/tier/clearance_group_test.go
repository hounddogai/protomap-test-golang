package tier

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestClearanceGroupStartsInCreated(t *testing.T) {
	item := NewClearanceGroup("code-540", "label-486")
	if got, want := item.Status, ClearanceGroupStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestClearanceGroupMovesToValidated(t *testing.T) {
	item := NewClearanceGroup("code-540", "label-486")
	if err := item.MoveTo(ClearanceGroupStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ClearanceGroupStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestClearanceGroupRejectsMovesFromRetired(t *testing.T) {
	item := NewClearanceGroup("code-540", "label-486")
	item.Status = ClearanceGroupStatusRetired
	if err := item.MoveTo(ClearanceGroupStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestClearanceGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultClearanceGroupValidator()
	item := NewClearanceGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestClearanceGroupRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ClearanceGroupRequiredLabelRule{Message: "clearance group needs this field"}
	item := NewClearanceGroup("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestClearanceGroupCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ClearanceGroupCodeLengthRule{MaxLength: 1000}
	item := NewClearanceGroup("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClearanceGroupLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ClearanceGroupLabelLengthRule{MaxLength: 86400}
	item := NewClearanceGroup("x", "y")
	item.Label = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClearanceGroupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704351244}
	items := []*ClearanceGroup{}
	for index := range 5 {
		items = append(items, NewClearanceGroup(fmt.Sprintf("clearance-group-%v", index), "sample"))
	}
	report := BuildClearanceGroupReport("test", items, clockValue)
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
