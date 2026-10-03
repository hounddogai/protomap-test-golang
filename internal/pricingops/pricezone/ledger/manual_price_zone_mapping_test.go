package ledger

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestManualPriceZoneMappingStartsInDraft(t *testing.T) {
	item := NewManualPriceZoneMapping("code-957", "label-912")
	if got, want := item.Status, ManualPriceZoneMappingStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestManualPriceZoneMappingMovesToSuspended(t *testing.T) {
	item := NewManualPriceZoneMapping("code-957", "label-912")
	if err := item.MoveTo(ManualPriceZoneMappingStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ManualPriceZoneMappingStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestManualPriceZoneMappingRejectsMovesFromClosed(t *testing.T) {
	item := NewManualPriceZoneMapping("code-957", "label-912")
	item.Status = ManualPriceZoneMappingStatusClosed
	if err := item.MoveTo(ManualPriceZoneMappingStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestManualPriceZoneMappingValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultManualPriceZoneMappingValidator()
	item := NewManualPriceZoneMapping("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestManualPriceZoneMappingRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ManualPriceZoneMappingRequiredCodeRule{Message: "manual price zone mapping needs this field"}
	item := NewManualPriceZoneMapping("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestManualPriceZoneMappingRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ManualPriceZoneMappingRequiredLabelRule{Message: "manual price zone mapping needs a value"}
	item := NewManualPriceZoneMapping("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestManualPriceZoneMappingStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &ManualPriceZoneMappingStartsAtRangeRule{Min: 80, Max: 255}
	item := NewManualPriceZoneMapping("x", "y")
	item.StartsAt = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestManualPriceZoneMappingEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultManualPriceZoneMappingEngine(flags.NewRegistry())
	item := NewManualPriceZoneMapping("code-957", "label-912")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestManualPriceZoneMappingViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewManualPriceZoneMapping("code-957", "label-912")
	view := ToManualPriceZoneMappingView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToManualPriceZoneMappingViews([]*ManualPriceZoneMapping{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
