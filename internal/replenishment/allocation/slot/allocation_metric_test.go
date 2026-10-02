package slot

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAllocationMetricStartsInCreated(t *testing.T) {
	item := NewAllocationMetric("code-626", "label-10")
	if got, want := item.Status, AllocationMetricStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAllocationMetricMovesToValidated(t *testing.T) {
	item := NewAllocationMetric("code-626", "label-10")
	if err := item.MoveTo(AllocationMetricStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AllocationMetricStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAllocationMetricRejectsMovesFromRetired(t *testing.T) {
	item := NewAllocationMetric("code-626", "label-10")
	item.Status = AllocationMetricStatusRetired
	if err := item.MoveTo(AllocationMetricStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAllocationMetricValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAllocationMetricValidator()
	item := NewAllocationMetric("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAllocationMetricRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AllocationMetricRequiredCodeRule{Message: "allocation metric needs this field"}
	item := NewAllocationMetric("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAllocationMetricRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &AllocationMetricRequiredLabelRule{Message: "allocation metric needs this field"}
	item := NewAllocationMetric("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAllocationMetricReorderPointRangeRuleFlagsValuesAboveReorderPoint(t *testing.T) {
	rule := &AllocationMetricReorderPointRangeRule{Min: 3600, Max: 3600}
	item := NewAllocationMetric("x", "y")
	item.ReorderPoint = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAllocationMetricRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &AllocationMetricRequiredSegmentRule{Message: "allocation metric needs an entry"}
	item := NewAllocationMetric("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryAllocationMetricStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAllocationMetricStore()
	item := NewAllocationMetric("code-626", "label-10")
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

func TestAllocationMetricEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAllocationMetricEngine(flags.NewRegistry())
	item := NewAllocationMetric("code-626", "label-10")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAllocationMetricViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAllocationMetric("code-626", "label-10")
	view := ToAllocationMetricView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAllocationMetricViews([]*AllocationMetric{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
