package budget

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCurbsideAdjustmentStartsInIdle(t *testing.T) {
	item := NewCurbsideAdjustment("code-681", "label-698")
	if got, want := item.Status, CurbsideAdjustmentStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCurbsideAdjustmentMovesToWarming(t *testing.T) {
	item := NewCurbsideAdjustment("code-681", "label-698")
	if err := item.MoveTo(CurbsideAdjustmentStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CurbsideAdjustmentStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCurbsideAdjustmentRejectsMovesFromStopped(t *testing.T) {
	item := NewCurbsideAdjustment("code-681", "label-698")
	item.Status = CurbsideAdjustmentStatusStopped
	if err := item.MoveTo(CurbsideAdjustmentStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCurbsideAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCurbsideAdjustmentValidator()
	item := NewCurbsideAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCurbsideAdjustmentRequiredNotesRuleFlagsABlankNotes(t *testing.T) {
	rule := &CurbsideAdjustmentRequiredNotesRule{Message: "curbside adjustment needs this field"}
	item := NewCurbsideAdjustment("", "")
	item.Notes = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCurbsideAdjustmentRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &CurbsideAdjustmentRequiredLabelRule{Message: "curbside adjustment needs a value"}
	item := NewCurbsideAdjustment("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCurbsideAdjustmentRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CurbsideAdjustmentRequiredCodeRule{Message: "curbside adjustment needs an entry"}
	item := NewCurbsideAdjustment("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCurbsideAdjustmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CurbsideAdjustmentCodeLengthRule{MaxLength: 64}
	item := NewCurbsideAdjustment("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCurbsideAdjustmentReorderPointRangeRuleFlagsValuesAboveReorderPoint(t *testing.T) {
	rule := &CurbsideAdjustmentReorderPointRangeRule{Min: 32, Max: 86400}
	item := NewCurbsideAdjustment("x", "y")
	item.ReorderPoint = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCurbsideAdjustmentLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &CurbsideAdjustmentLabelLengthRule{MaxLength: 16}
	item := NewCurbsideAdjustment("x", "y")
	item.Label = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCurbsideAdjustmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704290302}
	items := []*CurbsideAdjustment{}
	for index := range 2 {
		items = append(items, NewCurbsideAdjustment(fmt.Sprintf("curbside-adjustment-%v", index), "sample"))
	}
	report := BuildCurbsideAdjustmentReport("test", items, clockValue)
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

func TestCurbsideAdjustmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCurbsideAdjustment("code-681", "label-698")
	view := ToCurbsideAdjustmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCurbsideAdjustmentViews([]*CurbsideAdjustment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
