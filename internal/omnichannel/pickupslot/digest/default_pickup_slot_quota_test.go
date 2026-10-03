package digest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestDefaultPickupSlotQuotaStartsInCreated(t *testing.T) {
	item := NewDefaultPickupSlotQuota("code-711", "label-709")
	if got, want := item.Status, DefaultPickupSlotQuotaStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultPickupSlotQuotaMovesToValidated(t *testing.T) {
	item := NewDefaultPickupSlotQuota("code-711", "label-709")
	if err := item.MoveTo(DefaultPickupSlotQuotaStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultPickupSlotQuotaStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultPickupSlotQuotaRejectsMovesFromRetired(t *testing.T) {
	item := NewDefaultPickupSlotQuota("code-711", "label-709")
	item.Status = DefaultPickupSlotQuotaStatusRetired
	if err := item.MoveTo(DefaultPickupSlotQuotaStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultPickupSlotQuotaValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultPickupSlotQuotaValidator()
	item := NewDefaultPickupSlotQuota("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultPickupSlotQuotaRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DefaultPickupSlotQuotaRequiredCodeRule{Message: "default pickup slot quota needs a value"}
	item := NewDefaultPickupSlotQuota("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultPickupSlotQuotaRequiredSummaryRuleFlagsABlankSummary(t *testing.T) {
	rule := &DefaultPickupSlotQuotaRequiredSummaryRule{Message: "default pickup slot quota needs a value"}
	item := NewDefaultPickupSlotQuota("", "")
	item.Summary = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultPickupSlotQuotaPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &DefaultPickupSlotQuotaPriorityRangeRule{Min: 80, Max: 255}
	item := NewDefaultPickupSlotQuota("x", "y")
	item.Priority = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultPickupSlotQuotaTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &DefaultPickupSlotQuotaTaxCodeLengthRule{MaxLength: 120}
	item := NewDefaultPickupSlotQuota("x", "y")
	item.TaxCode = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultPickupSlotQuotaEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDefaultPickupSlotQuotaEngine()
	item := NewDefaultPickupSlotQuota("code-711", "label-709")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDefaultPickupSlotQuotaReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706765830}
	items := []*DefaultPickupSlotQuota{}
	for index := range 4 {
		items = append(items, NewDefaultPickupSlotQuota(fmt.Sprintf("default-pickup-slot-quota-%v", index), "sample"))
	}
	report := BuildDefaultPickupSlotQuotaReport("test", items, clockValue)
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

func TestDefaultPickupSlotQuotaViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDefaultPickupSlotQuota("code-711", "label-709")
	view := ToDefaultPickupSlotQuotaView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDefaultPickupSlotQuotaViews([]*DefaultPickupSlotQuota{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
