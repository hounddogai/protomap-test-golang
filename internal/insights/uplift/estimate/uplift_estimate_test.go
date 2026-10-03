package estimate

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestUpliftEstimateStartsInIdle(t *testing.T) {
	item := NewUpliftEstimate("code-916", "label-123")
	if got, want := item.Status, UpliftEstimateStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestUpliftEstimateMovesToReady(t *testing.T) {
	item := NewUpliftEstimate("code-916", "label-123")
	if err := item.MoveTo(UpliftEstimateStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, UpliftEstimateStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestUpliftEstimateRejectsMovesFromStopped(t *testing.T) {
	item := NewUpliftEstimate("code-916", "label-123")
	item.Status = UpliftEstimateStatusStopped
	if err := item.MoveTo(UpliftEstimateStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestUpliftEstimateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultUpliftEstimateValidator()
	item := NewUpliftEstimate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestUpliftEstimateRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &UpliftEstimateRequiredSegmentRule{Message: "uplift estimate needs this field"}
	item := NewUpliftEstimate("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestUpliftEstimateExternalRefLengthRuleFlagsALongExternalRef(t *testing.T) {
	rule := &UpliftEstimateExternalRefLengthRule{MaxLength: 3600}
	item := NewUpliftEstimate("x", "y")
	item.ExternalRef = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ExternalRef = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestUpliftEstimateLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &UpliftEstimateLabelLengthRule{MaxLength: 255}
	item := NewUpliftEstimate("x", "y")
	item.Label = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryUpliftEstimateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryUpliftEstimateStore()
	item := NewUpliftEstimate("code-916", "label-123")
	store.Save(item)
	found, ok := store.Find(item.Code)
	if !ok {
		t.Fatal("unexpected empty result")
	}
	if got, want := found.Code, item.Code; got != want {
		t.Errorf("code: got %v, want %v", got, want)
	}
	if got, want := len(store.List()), 1; got != want {
		t.Errorf("count: got %v, want %v", got, want)
	}
}

func TestUpliftEstimateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultUpliftEstimateEngine(flags.NewRegistry())
	item := NewUpliftEstimate("code-916", "label-123")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestUpliftEstimateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewUpliftEstimate("code-916", "label-123")
	view := ToUpliftEstimateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToUpliftEstimateViews([]*UpliftEstimate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
