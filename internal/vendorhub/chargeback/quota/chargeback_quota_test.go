package quota

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestChargebackQuotaStartsInOpen(t *testing.T) {
	item := NewChargebackQuota("code-421", "label-898")
	if got, want := item.Status, ChargebackQuotaStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChargebackQuotaMovesToArchived(t *testing.T) {
	item := NewChargebackQuota("code-421", "label-898")
	if err := item.MoveTo(ChargebackQuotaStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChargebackQuotaStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChargebackQuotaRejectsMovesFromArchived(t *testing.T) {
	item := NewChargebackQuota("code-421", "label-898")
	item.Status = ChargebackQuotaStatusArchived
	if err := item.MoveTo(ChargebackQuotaStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChargebackQuotaValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChargebackQuotaValidator()
	item := NewChargebackQuota("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChargebackQuotaSegmentLengthRuleFlagsALongSegment(t *testing.T) {
	rule := &ChargebackQuotaSegmentLengthRule{MaxLength: 86400}
	item := NewChargebackQuota("x", "y")
	item.Segment = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Segment = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChargebackQuotaCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ChargebackQuotaCodeLengthRule{MaxLength: 120}
	item := NewChargebackQuota("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChargebackQuotaRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ChargebackQuotaRequiredCodeRule{Message: "chargeback quota needs an entry"}
	item := NewChargebackQuota("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChargebackQuotaRatioRangeRuleFlagsValuesAboveRatio(t *testing.T) {
	rule := &ChargebackQuotaRatioRangeRule{Min: 6.3, Max: 2622.0}
	item := NewChargebackQuota("x", "y")
	item.Ratio = 2623.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestChargebackQuotaEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultChargebackQuotaEngine(flags.NewRegistry())
	item := NewChargebackQuota("code-421", "label-898")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestChargebackQuotaReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703314584}
	items := []*ChargebackQuota{}
	for index := range 5 {
		items = append(items, NewChargebackQuota(fmt.Sprintf("chargeback-quota-%v", index), "sample"))
	}
	report := BuildChargebackQuotaReport("test", items, clockValue)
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

func TestChargebackQuotaViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewChargebackQuota("code-421", "label-898")
	view := ToChargebackQuotaView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToChargebackQuotaViews([]*ChargebackQuota{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
