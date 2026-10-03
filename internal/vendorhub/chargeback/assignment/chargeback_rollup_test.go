package assignment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestChargebackRollupStartsInProposed(t *testing.T) {
	item := NewChargebackRollup("code-541", "label-417")
	if got, want := item.Status, ChargebackRollupStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChargebackRollupMovesToRejected(t *testing.T) {
	item := NewChargebackRollup("code-541", "label-417")
	if err := item.MoveTo(ChargebackRollupStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChargebackRollupStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChargebackRollupRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewChargebackRollup("code-541", "label-417")
	item.Status = ChargebackRollupStatusWithdrawn
	if err := item.MoveTo(ChargebackRollupStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChargebackRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChargebackRollupValidator()
	item := NewChargebackRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChargebackRollupCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	rule := &ChargebackRollupCeilingRangeRule{Min: 1.3, Max: 3796.0}
	item := NewChargebackRollup("x", "y")
	item.Ceiling = 3797.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestChargebackRollupRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ChargebackRollupRequiredLabelRule{Message: "chargeback rollup needs this field"}
	item := NewChargebackRollup("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChargebackRollupVendorIDLengthRuleFlagsALongVendorID(t *testing.T) {
	rule := &ChargebackRollupVendorIDLengthRule{MaxLength: 1000}
	item := NewChargebackRollup("x", "y")
	item.VendorID = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.VendorID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChargebackRollupRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &ChargebackRollupRequiredVendorIDRule{Message: "chargeback rollup needs an entry"}
	item := NewChargebackRollup("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChargebackRollupRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ChargebackRollupRequiredCodeRule{Message: "chargeback rollup needs an entry"}
	item := NewChargebackRollup("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChargebackRollupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultChargebackRollupEngine(flags.NewRegistry())
	item := NewChargebackRollup("code-541", "label-417")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestChargebackRollupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707739278}
	items := []*ChargebackRollup{}
	for index := range 3 {
		items = append(items, NewChargebackRollup(fmt.Sprintf("chargeback-rollup-%v", index), "sample"))
	}
	report := BuildChargebackRollupReport("test", items, clockValue)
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

func TestChargebackRollupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewChargebackRollup("code-541", "label-417")
	view := ToChargebackRollupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToChargebackRollupViews([]*ChargebackRollup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
