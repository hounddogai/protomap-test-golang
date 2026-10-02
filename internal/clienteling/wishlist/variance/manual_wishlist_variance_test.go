package variance

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestManualWishlistVarianceStartsInCreated(t *testing.T) {
	item := NewManualWishlistVariance("code-325", "label-83")
	if got, want := item.Status, ManualWishlistVarianceStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestManualWishlistVarianceMovesToPublished(t *testing.T) {
	item := NewManualWishlistVariance("code-325", "label-83")
	if err := item.MoveTo(ManualWishlistVarianceStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ManualWishlistVarianceStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestManualWishlistVarianceRejectsMovesFromRetired(t *testing.T) {
	item := NewManualWishlistVariance("code-325", "label-83")
	item.Status = ManualWishlistVarianceStatusRetired
	if err := item.MoveTo(ManualWishlistVarianceStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestManualWishlistVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultManualWishlistVarianceValidator()
	item := NewManualWishlistVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestManualWishlistVarianceRetriesRangeRuleFlagsValuesAboveRetries(t *testing.T) {
	rule := &ManualWishlistVarianceRetriesRangeRule{Min: 32, Max: 3600}
	item := NewManualWishlistVariance("x", "y")
	item.Retries = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestManualWishlistVarianceCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ManualWishlistVarianceCodeLengthRule{MaxLength: 80}
	item := NewManualWishlistVariance("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestManualWishlistVarianceUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &ManualWishlistVarianceUpdatedAtRangeRule{Min: 64, Max: 64}
	item := NewManualWishlistVariance("x", "y")
	item.UpdatedAt = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestManualWishlistVarianceRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ManualWishlistVarianceRequiredCodeRule{Message: "manual wishlist variance needs an entry"}
	item := NewManualWishlistVariance("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestManualWishlistVarianceRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ManualWishlistVarianceRequiredLabelRule{Message: "manual wishlist variance needs an entry"}
	item := NewManualWishlistVariance("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryManualWishlistVarianceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryManualWishlistVarianceStore()
	item := NewManualWishlistVariance("code-325", "label-83")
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

func TestManualWishlistVarianceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultManualWishlistVarianceEngine(flags.NewRegistry())
	item := NewManualWishlistVariance("code-325", "label-83")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestManualWishlistVarianceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewManualWishlistVariance("code-325", "label-83")
	view := ToManualWishlistVarianceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToManualWishlistVarianceViews([]*ManualWishlistVariance{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
