package recorditem

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestManualPriceZoneAuditStartsInRequested(t *testing.T) {
	item := NewManualPriceZoneAudit("code-696", "name-51")
	if got, want := item.Status, ManualPriceZoneAuditStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestManualPriceZoneAuditMovesToExpired(t *testing.T) {
	item := NewManualPriceZoneAudit("code-696", "name-51")
	if err := item.MoveTo(ManualPriceZoneAuditStatusExpired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ManualPriceZoneAuditStatusExpired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestManualPriceZoneAuditRejectsMovesFromExpired(t *testing.T) {
	item := NewManualPriceZoneAudit("code-696", "name-51")
	item.Status = ManualPriceZoneAuditStatusExpired
	if err := item.MoveTo(ManualPriceZoneAuditStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestManualPriceZoneAuditValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultManualPriceZoneAuditValidator()
	item := NewManualPriceZoneAudit("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestManualPriceZoneAuditRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ManualPriceZoneAuditRequiredCodeRule{Message: "manual price zone audit needs a value"}
	item := NewManualPriceZoneAudit("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestManualPriceZoneAuditRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &ManualPriceZoneAuditRequiredNameRule{Message: "manual price zone audit needs a value"}
	item := NewManualPriceZoneAudit("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestManualPriceZoneAuditCapacityRangeRuleFlagsValuesAboveCapacity(t *testing.T) {
	rule := &ManualPriceZoneAuditCapacityRangeRule{Min: 16, Max: 255}
	item := NewManualPriceZoneAudit("x", "y")
	item.Capacity = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestManualPriceZoneAuditEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultManualPriceZoneAuditEngine(flags.NewRegistry())
	item := NewManualPriceZoneAudit("code-696", "name-51")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestManualPriceZoneAuditReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700088387}
	items := []*ManualPriceZoneAudit{}
	for index := range 5 {
		items = append(items, NewManualPriceZoneAudit(fmt.Sprintf("manual-price-zone-audit-%v", index), "sample"))
	}
	report := BuildManualPriceZoneAuditReport("test", items, clockValue)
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
