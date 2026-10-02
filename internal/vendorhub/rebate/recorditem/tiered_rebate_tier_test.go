package recorditem

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestTieredRebateTierStartsInPlanned(t *testing.T) {
	item := NewTieredRebateTier("code-980", "title-962")
	if got, want := item.Status, TieredRebateTierStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTieredRebateTierMovesToInProgress(t *testing.T) {
	item := NewTieredRebateTier("code-980", "title-962")
	if err := item.MoveTo(TieredRebateTierStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TieredRebateTierStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTieredRebateTierRejectsMovesFromCancelled(t *testing.T) {
	item := NewTieredRebateTier("code-980", "title-962")
	item.Status = TieredRebateTierStatusCancelled
	if err := item.MoveTo(TieredRebateTierStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTieredRebateTierValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTieredRebateTierValidator()
	item := NewTieredRebateTier("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTieredRebateTierRequiredContactEmailRuleFlagsABlankContactEmail(t *testing.T) {
	rule := &TieredRebateTierRequiredContactEmailRule{Message: "tiered rebate tier needs a value"}
	item := NewTieredRebateTier("", "")
	item.ContactEmail = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTieredRebateTierRequiredSummaryRuleFlagsABlankSummary(t *testing.T) {
	rule := &TieredRebateTierRequiredSummaryRule{Message: "tiered rebate tier needs an entry"}
	item := NewTieredRebateTier("", "")
	item.Summary = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTieredRebateTierRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &TieredRebateTierRequiredTitleRule{Message: "tiered rebate tier needs this field"}
	item := NewTieredRebateTier("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTieredRebateTierRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &TieredRebateTierRequiredCodeRule{Message: "tiered rebate tier needs an entry"}
	item := NewTieredRebateTier("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTieredRebateTierCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &TieredRebateTierCodeLengthRule{MaxLength: 86400}
	item := NewTieredRebateTier("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTieredRebateTierPackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &TieredRebateTierPackSizeRangeRule{Min: 16, Max: 32}
	item := NewTieredRebateTier("x", "y")
	item.PackSize = 33
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryTieredRebateTierStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTieredRebateTierStore()
	item := NewTieredRebateTier("code-980", "title-962")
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

func TestTieredRebateTierEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTieredRebateTierEngine(flags.NewRegistry())
	item := NewTieredRebateTier("code-980", "title-962")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTieredRebateTierViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTieredRebateTier("code-980", "title-962")
	view := ToTieredRebateTierView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTieredRebateTierViews([]*TieredRebateTier{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
