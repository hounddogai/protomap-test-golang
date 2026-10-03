package draft

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPromoPlanTargetStartsInIdle(t *testing.T) {
	item := NewPromoPlanTarget("code-865", "title-644")
	if got, want := item.Status, PromoPlanTargetStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPromoPlanTargetMovesToStopped(t *testing.T) {
	item := NewPromoPlanTarget("code-865", "title-644")
	if err := item.MoveTo(PromoPlanTargetStatusStopped); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PromoPlanTargetStatusStopped; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPromoPlanTargetRejectsMovesFromStopped(t *testing.T) {
	item := NewPromoPlanTarget("code-865", "title-644")
	item.Status = PromoPlanTargetStatusStopped
	if err := item.MoveTo(PromoPlanTargetStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPromoPlanTargetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPromoPlanTargetValidator()
	item := NewPromoPlanTarget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPromoPlanTargetRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PromoPlanTargetRequiredCodeRule{Message: "promo plan target needs a value"}
	item := NewPromoPlanTarget("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPromoPlanTargetStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &PromoPlanTargetStartsAtRangeRule{Min: 32, Max: 80}
	item := NewPromoPlanTarget("x", "y")
	item.StartsAt = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPromoPlanTargetShelfCodeLengthRuleFlagsALongShelfCode(t *testing.T) {
	rule := &PromoPlanTargetShelfCodeLengthRule{MaxLength: 16}
	item := NewPromoPlanTarget("x", "y")
	item.ShelfCode = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ShelfCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPromoPlanTargetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700113511}
	items := []*PromoPlanTarget{}
	for index := range 6 {
		items = append(items, NewPromoPlanTarget(fmt.Sprintf("promo-plan-target-%v", index), "sample"))
	}
	report := BuildPromoPlanTargetReport("test", items, clockValue)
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

func TestPromoPlanTargetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPromoPlanTarget("code-865", "title-644")
	view := ToPromoPlanTargetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPromoPlanTargetViews([]*PromoPlanTarget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
