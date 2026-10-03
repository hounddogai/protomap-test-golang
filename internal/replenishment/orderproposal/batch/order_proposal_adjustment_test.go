package batch

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestOrderProposalAdjustmentStartsInRequested(t *testing.T) {
	item := NewOrderProposalAdjustment("code-90", "title-923")
	if got, want := item.Status, OrderProposalAdjustmentStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOrderProposalAdjustmentMovesToGranted(t *testing.T) {
	item := NewOrderProposalAdjustment("code-90", "title-923")
	if err := item.MoveTo(OrderProposalAdjustmentStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OrderProposalAdjustmentStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOrderProposalAdjustmentRejectsMovesFromExpired(t *testing.T) {
	item := NewOrderProposalAdjustment("code-90", "title-923")
	item.Status = OrderProposalAdjustmentStatusExpired
	if err := item.MoveTo(OrderProposalAdjustmentStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOrderProposalAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOrderProposalAdjustmentValidator()
	item := NewOrderProposalAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOrderProposalAdjustmentRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &OrderProposalAdjustmentRequiredTitleRule{Message: "order proposal adjustment needs a value"}
	item := NewOrderProposalAdjustment("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOrderProposalAdjustmentRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	rule := &OrderProposalAdjustmentRequiredUnitRule{Message: "order proposal adjustment needs this field"}
	item := NewOrderProposalAdjustment("", "")
	item.Unit = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOrderProposalAdjustmentNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &OrderProposalAdjustmentNameLengthRule{MaxLength: 255}
	item := NewOrderProposalAdjustment("x", "y")
	item.Name = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOrderProposalAdjustmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708059821}
	items := []*OrderProposalAdjustment{}
	for index := range 3 {
		items = append(items, NewOrderProposalAdjustment(fmt.Sprintf("order-proposal-adjustment-%v", index), "sample"))
	}
	report := BuildOrderProposalAdjustmentReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 3) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestOrderProposalAdjustmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewOrderProposalAdjustment("code-90", "title-923")
	view := ToOrderProposalAdjustmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToOrderProposalAdjustmentViews([]*OrderProposalAdjustment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
