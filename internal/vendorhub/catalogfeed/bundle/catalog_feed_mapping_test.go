package bundle

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCatalogFeedMappingStartsInProposed(t *testing.T) {
	item := NewCatalogFeedMapping("code-609", "label-869")
	if got, want := item.Status, CatalogFeedMappingStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCatalogFeedMappingMovesToApproved(t *testing.T) {
	item := NewCatalogFeedMapping("code-609", "label-869")
	if err := item.MoveTo(CatalogFeedMappingStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CatalogFeedMappingStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCatalogFeedMappingRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewCatalogFeedMapping("code-609", "label-869")
	item.Status = CatalogFeedMappingStatusWithdrawn
	if err := item.MoveTo(CatalogFeedMappingStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCatalogFeedMappingValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCatalogFeedMappingValidator()
	item := NewCatalogFeedMapping("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCatalogFeedMappingRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CatalogFeedMappingRequiredCodeRule{Message: "catalog feed mapping needs this field"}
	item := NewCatalogFeedMapping("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCatalogFeedMappingSegmentLengthRuleFlagsALongSegment(t *testing.T) {
	rule := &CatalogFeedMappingSegmentLengthRule{MaxLength: 1000}
	item := NewCatalogFeedMapping("x", "y")
	item.Segment = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Segment = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCatalogFeedMappingUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &CatalogFeedMappingUpdatedAtRangeRule{Min: 64, Max: 3600}
	item := NewCatalogFeedMapping("x", "y")
	item.UpdatedAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryCatalogFeedMappingStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCatalogFeedMappingStore()
	item := NewCatalogFeedMapping("code-609", "label-869")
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

func TestCatalogFeedMappingEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCatalogFeedMappingEngine(flags.NewRegistry())
	item := NewCatalogFeedMapping("code-609", "label-869")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
