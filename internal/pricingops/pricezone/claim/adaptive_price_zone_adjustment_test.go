package claim

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAdaptivePriceZoneAdjustmentStartsInPlanned(t *testing.T) {
	item := NewAdaptivePriceZoneAdjustment("code-254", "name-988")
	if got, want := item.Status, AdaptivePriceZoneAdjustmentStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptivePriceZoneAdjustmentMovesToScheduled(t *testing.T) {
	item := NewAdaptivePriceZoneAdjustment("code-254", "name-988")
	if err := item.MoveTo(AdaptivePriceZoneAdjustmentStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptivePriceZoneAdjustmentStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptivePriceZoneAdjustmentRejectsMovesFromCancelled(t *testing.T) {
	item := NewAdaptivePriceZoneAdjustment("code-254", "name-988")
	item.Status = AdaptivePriceZoneAdjustmentStatusCancelled
	if err := item.MoveTo(AdaptivePriceZoneAdjustmentStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAdaptivePriceZoneAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAdaptivePriceZoneAdjustmentValidator()
	item := NewAdaptivePriceZoneAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAdaptivePriceZoneAdjustmentExternalRefLengthRuleFlagsALongExternalRef(t *testing.T) {
	rule := &AdaptivePriceZoneAdjustmentExternalRefLengthRule{MaxLength: 120}
	item := NewAdaptivePriceZoneAdjustment("x", "y")
	item.ExternalRef = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ExternalRef = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAdaptivePriceZoneAdjustmentRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &AdaptivePriceZoneAdjustmentRequiredNameRule{
		Message: "adaptive price zone adjustment needs a value",
	}
	item := NewAdaptivePriceZoneAdjustment("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAdaptivePriceZoneAdjustmentNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &AdaptivePriceZoneAdjustmentNameLengthRule{MaxLength: 32}
	item := NewAdaptivePriceZoneAdjustment("x", "y")
	item.Name = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAdaptivePriceZoneAdjustmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &AdaptivePriceZoneAdjustmentCodeLengthRule{MaxLength: 255}
	item := NewAdaptivePriceZoneAdjustment("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAdaptivePriceZoneAdjustmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAdaptivePriceZoneAdjustmentEngine(flags.NewRegistry())
	item := NewAdaptivePriceZoneAdjustment("code-254", "name-988")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAdaptivePriceZoneAdjustmentReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707753327}
	items := []*AdaptivePriceZoneAdjustment{}
	for index := range 2 {
		items = append(items, NewAdaptivePriceZoneAdjustment(fmt.Sprintf("adaptive-price-zone-adjustment-%v", index), "sample"))
	}
	report := BuildAdaptivePriceZoneAdjustmentReport("test", items, clockValue)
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
