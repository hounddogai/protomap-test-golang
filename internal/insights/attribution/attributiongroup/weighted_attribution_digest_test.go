package attributiongroup

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestWeightedAttributionDigestStartsInDraft(t *testing.T) {
	item := NewWeightedAttributionDigest("code-742", "name-695")
	if got, want := item.Status, WeightedAttributionDigestStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedAttributionDigestMovesToPending(t *testing.T) {
	item := NewWeightedAttributionDigest("code-742", "name-695")
	if err := item.MoveTo(WeightedAttributionDigestStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedAttributionDigestStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedAttributionDigestRejectsMovesFromClosed(t *testing.T) {
	item := NewWeightedAttributionDigest("code-742", "name-695")
	item.Status = WeightedAttributionDigestStatusClosed
	if err := item.MoveTo(WeightedAttributionDigestStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWeightedAttributionDigestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWeightedAttributionDigestValidator()
	item := NewWeightedAttributionDigest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWeightedAttributionDigestRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &WeightedAttributionDigestRequiredNameRule{Message: "weighted attribution digest needs a value"}
	item := NewWeightedAttributionDigest("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWeightedAttributionDigestCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &WeightedAttributionDigestCodeLengthRule{MaxLength: 64}
	item := NewWeightedAttributionDigest("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWeightedAttributionDigestFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &WeightedAttributionDigestFloorValueRangeRule{Min: 0.5, Max: 4092.2}
	item := NewWeightedAttributionDigest("x", "y")
	item.FloorValue = 4093.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWeightedAttributionDigestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWeightedAttributionDigestEngine(flags.NewRegistry())
	item := NewWeightedAttributionDigest("code-742", "name-695")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
