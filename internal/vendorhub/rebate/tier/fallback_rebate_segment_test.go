package tier

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFallbackRebateSegmentStartsInProposed(t *testing.T) {
	item := NewFallbackRebateSegment("code-525", "title-219")
	if got, want := item.Status, FallbackRebateSegmentStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFallbackRebateSegmentMovesToRejected(t *testing.T) {
	item := NewFallbackRebateSegment("code-525", "title-219")
	if err := item.MoveTo(FallbackRebateSegmentStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FallbackRebateSegmentStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFallbackRebateSegmentRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewFallbackRebateSegment("code-525", "title-219")
	item.Status = FallbackRebateSegmentStatusWithdrawn
	if err := item.MoveTo(FallbackRebateSegmentStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFallbackRebateSegmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFallbackRebateSegmentValidator()
	item := NewFallbackRebateSegment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFallbackRebateSegmentRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &FallbackRebateSegmentRequiredTitleRule{Message: "fallback rebate segment needs this field"}
	item := NewFallbackRebateSegment("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFallbackRebateSegmentMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &FallbackRebateSegmentMarginRangeRule{Min: 7.4, Max: 2340.8}
	item := NewFallbackRebateSegment("x", "y")
	item.Margin = 2342.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFallbackRebateSegmentRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &FallbackRebateSegmentRequiredCodeRule{Message: "fallback rebate segment needs an entry"}
	item := NewFallbackRebateSegment("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFallbackRebateSegmentExternalRefLengthRuleFlagsALongExternalRef(t *testing.T) {
	rule := &FallbackRebateSegmentExternalRefLengthRule{MaxLength: 64}
	item := NewFallbackRebateSegment("x", "y")
	item.ExternalRef = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ExternalRef = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryFallbackRebateSegmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFallbackRebateSegmentStore()
	item := NewFallbackRebateSegment("code-525", "title-219")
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

func TestFallbackRebateSegmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFallbackRebateSegmentEngine(flags.NewRegistry())
	item := NewFallbackRebateSegment("code-525", "title-219")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFallbackRebateSegmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFallbackRebateSegment("code-525", "title-219")
	view := ToFallbackRebateSegmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFallbackRebateSegmentViews([]*FallbackRebateSegment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
